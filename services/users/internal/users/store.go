package users

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "strings"
 "time"

 "github.com/lib/pq"
)

//go:embed migrations/001_profiles.sql
var migration string

var ErrMissing = errors.New("profile not found")
var ErrConflict = errors.New("profile conflict")

type Profile struct {
 AccountID string `json:"account_id"`
 Username string `json:"username"`
 DisplayName string `json:"display_name"`
 Bio string `json:"bio"`
 Visibility string `json:"visibility"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}
type Store interface {
 Ping(context.Context) error
 Create(context.Context,Profile)(Profile,error)
 Update(context.Context,Profile)(Profile,error)
 Own(context.Context,string)(Profile,error)
 Visible(context.Context,string,string)(Profile,error)
 Search(context.Context,string,string,int)([]Profile,error)
}
type Postgres struct{DB *sql.DB}

func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716431)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS users_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 var exists bool
 if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM users_schema_versions WHERE version=1)").Scan(&exists);err!=nil{return err}
 if !exists{
  if _,err=tx.ExecContext(ctx,migration);err!=nil{return err}
  if _,err=tx.ExecContext(ctx,"INSERT INTO users_schema_versions(version) VALUES(1)");err!=nil{return err}
 }
 return tx.Commit()
}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
const columns="account_id,username,display_name,bio,visibility,created_at,updated_at"
type scanner interface{Scan(...any)error}
func scan(s scanner)(p Profile,err error){
 err=s.Scan(&p.AccountID,&p.Username,&p.DisplayName,&p.Bio,&p.Visibility,&p.CreatedAt,&p.UpdatedAt)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing}
 var pe *pq.Error
 if errors.As(err,&pe)&&pe.Code=="23505"{err=ErrConflict}
 return
}
func(p Postgres) Create(ctx context.Context,v Profile)(Profile,error){
 return scan(p.DB.QueryRowContext(ctx,"INSERT INTO profiles(account_id,username,display_name,bio,visibility) VALUES($1,$2,$3,$4,$5) RETURNING "+columns,v.AccountID,v.Username,v.DisplayName,v.Bio,v.Visibility))
}
func(p Postgres) Update(ctx context.Context,v Profile)(Profile,error){
 return scan(p.DB.QueryRowContext(ctx,"UPDATE profiles SET username=$2,display_name=$3,bio=$4,visibility=$5,updated_at=clock_timestamp() WHERE account_id=$1 RETURNING "+columns,v.AccountID,v.Username,v.DisplayName,v.Bio,v.Visibility))
}
func(p Postgres) Own(ctx context.Context,id string)(Profile,error){
 return scan(p.DB.QueryRowContext(ctx,"SELECT "+columns+" FROM profiles WHERE account_id=$1",id))
}
func(p Postgres) Visible(ctx context.Context,viewer,username string)(Profile,error){
 return scan(p.DB.QueryRowContext(ctx,"SELECT "+columns+" FROM profiles WHERE username=$1 AND (visibility='public' OR account_id=$2)",username,viewer))
}
func(p Postgres) Search(ctx context.Context,prefix,after string,limit int)([]Profile,error){
 if limit<1||limit>51{return nil,errors.New("invalid search limit")}
 pattern:=strings.ReplaceAll(prefix,"_","!_")+"%"
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+columns+" FROM profiles WHERE visibility='public' AND username LIKE $1 ESCAPE '!' AND username COLLATE \"C\">$2 ORDER BY username COLLATE \"C\" LIMIT $3",pattern,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 result:=make([]Profile,0,limit)
 for rows.Next(){v,err:=scan(rows);if err!=nil{return nil,err};result=append(result,v)}
 return result,rows.Err()
}
