package community

import (
 "context"
 "database/sql"
 _ "embed"
 "errors"
 "time"

 _ "github.com/lib/pq"
)

//go:embed migrations/001_community.sql
var migration string

//go:embed migrations/002_bans.sql
var bansMigration string

//go:embed migrations/003_administration.sql
var administrationMigration string

var ErrMissing=errors.New("community not found")
var ErrForbidden=errors.New("operation forbidden")
var ErrState=errors.New("invalid membership transition")
type Community struct{
 ID string `json:"id"`
 OwnerID string `json:"owner_id"`
 Kind string `json:"kind"`
 Name string `json:"name"`
 Description string `json:"description"`
 Visibility string `json:"visibility"`
 Role string `json:"my_role"`
 AvatarID string `json:"avatar_id"`
 CoverID string `json:"cover_id"`
 Archived bool `json:"archived"`
 CreatedAt time.Time `json:"created_at"`
 UpdatedAt time.Time `json:"updated_at"`
}
type Member struct{
 AccountID string `json:"account_id"`
 Role string `json:"role"`
 JoinedAt time.Time `json:"joined_at"`
}
type Store interface{
 Ping(context.Context)error
 Create(context.Context,Community)(Community,error)
 Get(context.Context,string,string)(Community,error)
 List(context.Context,string,string,int,bool)([]Community,error)
 Update(context.Context,string,string,Community)(Community,error)
 Join(context.Context,string,string)(string,error)
 Leave(context.Context,string,string)error
 Members(context.Context,string,string,string,int,bool)([]Member,error)
 Change(context.Context,string,string,string,string)error
}
type Postgres struct{DB *sql.DB}
func(p Postgres) Ping(ctx context.Context)error{return p.DB.PingContext(ctx)}
func(p Postgres) Migrate(ctx context.Context)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"SELECT pg_advisory_xact_lock(28716491)");err!=nil{return err}
 if _,err=tx.ExecContext(ctx,"CREATE TABLE IF NOT EXISTS community_schema_versions(version INTEGER PRIMARY KEY)");err!=nil{return err}
 for i,sqlText:=range []string{migration,bansMigration,administrationMigration}{
  version:=i+1;var exists bool
  if err=tx.QueryRowContext(ctx,"SELECT EXISTS(SELECT 1 FROM community_schema_versions WHERE version=$1)",version).Scan(&exists);err!=nil{return err}
  if !exists{if _,err=tx.ExecContext(ctx,sqlText);err!=nil{return err};if _,err=tx.ExecContext(ctx,"INSERT INTO community_schema_versions VALUES($1)",version);err!=nil{return err}}
 }
 return tx.Commit()
}
type scanner interface{Scan(...any)error}
const cols="c.id,c.owner_id,c.kind,c.name,c.description,c.visibility,COALESCE(m.role,'none'),c.created_at,c.updated_at,c.avatar_id,c.cover_id,c.archived"
const joined=" FROM communities c LEFT JOIN community_members m ON m.community_id=c.id AND m.account_id=$1"
func scan(s scanner)(v Community,err error){
 err=s.Scan(&v.ID,&v.OwnerID,&v.Kind,&v.Name,&v.Description,&v.Visibility,&v.Role,&v.CreatedAt,&v.UpdatedAt,&v.AvatarID,&v.CoverID,&v.Archived)
 if errors.Is(err,sql.ErrNoRows){err=ErrMissing};return
}
func active(role string)bool{return role=="owner"||role=="admin"||role=="moderator"||role=="member"}
func staff(role string)bool{return role=="owner"||role=="admin"||role=="moderator"}
func(p Postgres) Create(ctx context.Context,v Community)(Community,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Community{},err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,"INSERT INTO communities(id,owner_id,kind,name,description,visibility) VALUES($1,$2,$3,$4,$5,$6)",v.ID,v.OwnerID,v.Kind,v.Name,v.Description,v.Visibility);err!=nil{return Community{},err}
 if _,err=tx.ExecContext(ctx,"INSERT INTO community_members(community_id,account_id,role) VALUES($1,$2,'owner')",v.ID,v.OwnerID);err!=nil{return Community{},err}
 if err=audit(ctx,tx,v.ID,v.OwnerID,"","create","","");err!=nil{return Community{},err}
 out,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",v.OwnerID,v.ID));if err!=nil{return Community{},err}
 return out,tx.Commit()
}
func(p Postgres) Get(ctx context.Context,id,actor string)(Community,error){
 return scan(p.DB.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2 AND NOT c.archived AND COALESCE(m.role,'none')<>'banned' AND (c.visibility='public' OR m.role IN ('owner','admin','moderator','member'))",actor,id))
}
func(p Postgres) List(ctx context.Context,actor,after string,limit int,own bool)([]Community,error){
 if limit<1||limit>51{return nil,ErrState}
 condition:="c.visibility='public' AND COALESCE(m.role,'none')<>'banned'"
 if own{condition="m.role IN ('owner','admin','moderator','member')"}
 rows,err:=p.DB.QueryContext(ctx,"SELECT "+cols+joined+" WHERE c.id>$2 AND NOT c.archived AND "+condition+" ORDER BY c.id LIMIT $3",actor,after,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]Community{};for rows.Next(){v,e:=scan(rows);if e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
// All membership and metadata mutations take the same community row lock.
// Authorization and changes are committed in one local transaction.
func lock(ctx context.Context,tx *sql.Tx,id,actor string)(Community,error){
 v,err:=lockRaw(ctx,tx,id,actor);if err==nil&&v.Archived{return Community{},ErrMissing};return v,err
}
func lockRaw(ctx context.Context,tx *sql.Tx,id,actor string)(Community,error){
 var ignored string
 err:=tx.QueryRowContext(ctx,"SELECT id FROM communities WHERE id=$1 FOR UPDATE",id).Scan(&ignored)
 if errors.Is(err,sql.ErrNoRows){return Community{},ErrMissing};if err!=nil{return Community{},err}
 return scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id))
}
func(p Postgres) Update(ctx context.Context,id,actor string,v Community)(Community,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return Community{},err};defer tx.Rollback()
 current,err:=lock(ctx,tx,id,actor);if err!=nil{return Community{},err}
 if current.Role!="owner"&&current.Role!="admin"{return Community{},ErrForbidden}
 // Only the owner may change visibility.
 if current.Role!="owner"&&v.Visibility!=current.Visibility{return Community{},ErrForbidden}
 if _,err=tx.ExecContext(ctx,"UPDATE communities SET name=$2,description=$3,visibility=$4,updated_at=clock_timestamp() WHERE id=$1",id,v.Name,v.Description,v.Visibility);err!=nil{return Community{},err}
 if err=audit(ctx,tx,id,actor,"","update","","");err!=nil{return Community{},err}
 out,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id));if err!=nil{return Community{},err}
 return out,tx.Commit()
}
func(p Postgres) Join(ctx context.Context,id,actor string)(string,error){
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 v,err:=lock(ctx,tx,id,actor);if err!=nil{return "",err}
 if v.Role=="banned"{return "",ErrForbidden}
 if v.Role!="none"{return v.Role,tx.Commit()}
 role:="member";if v.Visibility=="private"{role="pending"}
 if _,err=tx.ExecContext(ctx,"INSERT INTO community_members(community_id,account_id,role) VALUES($1,$2,$3)",id,actor,role);err!=nil{return "",err}
 return role,tx.Commit()
}
func(p Postgres) Leave(ctx context.Context,id,actor string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 v,err:=lock(ctx,tx,id,actor);if err!=nil{return err}
 if v.Role=="owner"||v.Role=="banned"{return ErrForbidden}
 if v.Role=="none"{return ErrMissing}
 if _,err=tx.ExecContext(ctx,"DELETE FROM community_members WHERE community_id=$1 AND account_id=$2",id,actor);err!=nil{return err}
 return tx.Commit()
}
func(p Postgres) Members(ctx context.Context,id,actor,after string,limit int,pending bool)([]Member,error){
 if limit<1||limit>51{return nil,ErrState}
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true,Isolation:sql.LevelRepeatableRead});if err!=nil{return nil,err};defer tx.Rollback()
 v,err:=scan(tx.QueryRowContext(ctx,"SELECT "+cols+joined+" WHERE c.id=$2",actor,id));if err!=nil{return nil,err}
 if v.Archived||!active(v.Role){return nil,ErrMissing}
 if pending&&!staff(v.Role){return nil,ErrForbidden}
 rows,err:=tx.QueryContext(ctx,"SELECT account_id,role,joined_at FROM community_members WHERE community_id=$1 AND account_id>$2 AND role<>'banned' AND (role='pending')=$3 ORDER BY account_id LIMIT $4",id,after,pending,limit)
 if err!=nil{return nil,err}
 out:=[]Member{};for rows.Next(){var v Member;if err=rows.Scan(&v.AccountID,&v.Role,&v.JoinedAt);err!=nil{rows.Close();return nil,err};out=append(out,v)}
 err=rows.Err();rows.Close();if err!=nil{return nil,err};return out,tx.Commit()
}
func(p Postgres) Change(ctx context.Context,id,actor,target,op string)error{
 tx,err:=p.DB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 v,err:=lock(ctx,tx,id,actor);if err!=nil{return err}
 if !staff(v.Role)||actor==target{return ErrForbidden}
 var role string
 err=tx.QueryRowContext(ctx,"SELECT role FROM community_members WHERE community_id=$1 AND account_id=$2",id,target).Scan(&role)
 if errors.Is(err,sql.ErrNoRows){return ErrMissing};if err!=nil{return err}
 if role=="owner"{return ErrForbidden}
 next:=""
 switch op{
 case "approve":if role!="pending"{return ErrState};next="member"
 case "reject":if role!="pending"{return ErrState}
 case "ban":if role=="banned"{return nil};if role!="member"&&role!="pending"&&v.Role!="owner"{return ErrForbidden};next="banned"
 case "unban":if role!="banned"{return ErrState}
 case "remove":if role=="pending"||role=="banned"{return ErrState};if role!="member"&&v.Role!="owner"{return ErrForbidden}
 case "admin","moderator","member":if v.Role!="owner"{return ErrForbidden};if !active(role){return ErrState};next=op
 default:return ErrState
 }
 if next==""{_,err=tx.ExecContext(ctx,"DELETE FROM community_members WHERE community_id=$1 AND account_id=$2",id,target)}else{_,err=tx.ExecContext(ctx,"UPDATE community_members SET role=$3 WHERE community_id=$1 AND account_id=$2",id,target,next)}
 if err!=nil{return err}
 if role!=next{if err=audit(ctx,tx,id,actor,target,op,role,next);err!=nil{return err}}
 return tx.Commit()
}
