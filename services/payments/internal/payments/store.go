package payments

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "regexp"
 "sort"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 _ "github.com/lib/pq"
)
//go:embed migrations/001_credits.sql
var migration string

//go:embed migrations/002_catalog.sql
var catalogMigration string

const Treasury="00000000000000000000000000000000"
const MaxAmount int64=1000000
const MaxBalance int64=1000000000
var idPattern=regexp.MustCompile("^[0-9a-f]{32}$")
var ErrConflict=errors.New("idempotency conflict")
var ErrInsufficient=errors.New("insufficient credits")
var ErrCapacity=errors.New("wallet capacity exceeded")
var ErrInvalid=errors.New("invalid credit operation")
func accountID(v string)bool{return v!=Treasury&&idPattern.MatchString(v)}
type Command struct{
 Actor string `json:"actor_id"`
 Request string `json:"request_id"`
 Kind string `json:"kind"`
 Debit string `json:"debit_id"`
 Credit string `json:"credit_id"`
 Amount int64 `json:"amount"`
 Reason string `json:"reason,omitempty"`
}
func(c Command) Valid()bool{
 if !accountID(c.Actor)||!idPattern.MatchString(c.Request)||!idPattern.MatchString(c.Debit)||!idPattern.MatchString(c.Credit)||c.Debit==c.Credit||c.Amount<1||c.Amount>MaxAmount||!utf8.ValidString(c.Reason)||utf8.RuneCountInString(c.Reason)>200||strings.TrimSpace(c.Reason)!=c.Reason{return false}
 for _,r:=range c.Reason{if unicode.IsControl(r){return false}}
 switch c.Kind{
 case "grant":return c.Debit==Treasury&&accountID(c.Credit)&&c.Reason!=""
 case "revoke":return c.Credit==Treasury&&accountID(c.Debit)&&c.Reason!=""
 case "transfer":return c.Debit==c.Actor&&accountID(c.Credit)&&c.Reason==""
 case "purchase":return c.Debit==c.Actor&&accountID(c.Credit)&&idPattern.MatchString(c.Reason)
 };return false
}
type Entry struct{
 Seq int64 `json:"seq"`
 Command
 Created time.Time `json:"created_at"`
}
type WalletEntry struct{
 Seq int64 `json:"seq"`
 Kind string `json:"kind"`
 Delta int64 `json:"delta"`
 Counterparty string `json:"counterparty_id,omitempty"`
 Created time.Time `json:"created_at"`
}
type Store interface{
 Ping(context.Context)error
 Balance(context.Context,string)(int64,error)
 Apply(context.Context,Command)(Entry,error)
 History(context.Context,string,int64,int)([]WalletEntry,error)
 Audit(context.Context,int64,int)([]Entry,error)
}
type Postgres struct{DB *sql.DB}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716521)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS payment_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i,body:=range []string{migration,catalogMigration}{
  version:=i+1;var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM payment_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists{if _,err=tx.ExecContext(ctx,body);err!=nil{return err};if _,err=tx.ExecContext(ctx,"INSERT INTO payment_schema_versions VALUES($1)",version);err!=nil{return err}}
 }
 return tx.Commit()
}
func(p Postgres) Balance(ctx context.Context,owner string)(int64,error){
 if !accountID(owner){return 0,ErrInvalid}
 var n int64
 err:=p.DB.QueryRowContext(ctx,"SELECT balance FROM credit_wallets WHERE account_id=$1",owner).Scan(&n)
 if errors.Is(err,sql.ErrNoRows){return 0,nil};return n,err
}
const cols="seq,actor_id,request_id,kind,debit_id,credit_id,amount,reason,created_at"
type scanner interface{Scan(...any)error}
func scan(s scanner)(v Entry,err error){
 err=s.Scan(&v.Seq,&v.Actor,&v.Request,&v.Kind,&v.Debit,&v.Credit,&v.Amount,&v.Reason,&v.Created);return
}
// The treasury is a virtual ledger counterparty, not a spendable wallet.
// A successful grant increases circulating credits; a revoke burns them.
// Lock all real wallets in the same order, so concurrent transfers cannot
// overspend or deadlock through reversed participant order.
func(p Postgres) Apply(ctx context.Context,c Command)(Entry,error){
 if !c.Valid()||c.Kind=="purchase"{return Entry{},ErrInvalid}
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Entry{},err};defer tx.Rollback()
 v,err:=applyTx(ctx,tx,c);if err!=nil{return Entry{},err};return v,tx.Commit()
}
func applyTx(ctx context.Context,tx *sql.Tx,c Command)(Entry,error){
 if !c.Valid(){return Entry{},ErrInvalid}
 v,err:=scan(tx.QueryRowContext(ctx,`INSERT INTO credit_ledger(actor_id,request_id,kind,debit_id,credit_id,amount,reason)
 VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(actor_id,request_id) DO NOTHING RETURNING `+cols,c.Actor,c.Request,c.Kind,c.Debit,c.Credit,c.Amount,c.Reason))
 if errors.Is(err,sql.ErrNoRows){
  v,err=scan(tx.QueryRowContext(ctx,"SELECT "+cols+" FROM credit_ledger WHERE actor_id=$1 AND request_id=$2",c.Actor,c.Request))
  if err!=nil{return Entry{},err}
  if v.Command!=c{return Entry{},ErrConflict}
  return v,nil
 };if err!=nil{return Entry{},err}
 ids:=[]string{}
 if c.Debit!=Treasury{ids=append(ids,c.Debit)}
 if c.Credit!=Treasury{ids=append(ids,c.Credit)}
 sort.Strings(ids)
 balances:=map[string]int64{}
 for _,id:=range ids{
  if _,err=tx.ExecContext(ctx,"INSERT INTO credit_wallets(account_id) VALUES($1) ON CONFLICT DO NOTHING",id);err!=nil{return Entry{},err}
  var balance int64
  if err=tx.QueryRowContext(ctx,"SELECT balance FROM credit_wallets WHERE account_id=$1 FOR UPDATE",id).Scan(&balance);err!=nil{return Entry{},err}
  balances[id]=balance
 }
 if c.Debit!=Treasury&&balances[c.Debit]<c.Amount{return Entry{},ErrInsufficient}
 if c.Credit!=Treasury&&balances[c.Credit]>MaxBalance-c.Amount{return Entry{},ErrCapacity}
 for _,id:=range ids{
  delta:=c.Amount;if id==c.Debit{delta=-delta}
  if _,err=tx.ExecContext(ctx,"UPDATE credit_wallets SET balance=balance+$2 WHERE account_id=$1",id,delta);err!=nil{return Entry{},err}
 }
 return v,nil
}
func(p Postgres) History(ctx context.Context,owner string,before int64,limit int)([]WalletEntry,error){
 if !accountID(owner)||before<0||limit<1||limit>51{return nil,ErrInvalid}
 rows,err:=p.DB.QueryContext(ctx,`SELECT seq,kind,CASE WHEN debit_id=$1 THEN -amount ELSE amount END,
 CASE WHEN kind NOT IN ('transfer','purchase') THEN '' WHEN debit_id=$1 THEN credit_id ELSE debit_id END,created_at
 FROM credit_ledger WHERE (debit_id=$1 OR credit_id=$1) AND ($2::bigint=0 OR seq<$2)
 ORDER BY seq DESC LIMIT $3`,owner,before,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]WalletEntry{};for rows.Next(){var v WalletEntry;if err=rows.Scan(&v.Seq,&v.Kind,&v.Delta,&v.Counterparty,&v.Created);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}
func(p Postgres) Audit(ctx context.Context,before int64,limit int)([]Entry,error){
 if before<0||limit<1||limit>51{return nil,ErrInvalid}
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+cols+" FROM credit_ledger WHERE ($1::bigint=0 OR seq<$1) ORDER BY seq DESC LIMIT $2",before,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Entry{};for rows.Next(){v,e:=scan(rows);if e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
