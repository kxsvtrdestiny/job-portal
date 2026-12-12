package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
	"net"
	"net/mail"
	"os"
	p "portal/api"
	"strings"
)

type server struct{ p.UnimplementedPortalServer }
type M = map[string]any
type R = p.Reply
type Q = p.Request

var db *sql.DB
var env = os.Getenv
var bad = status.Error(codes.InvalidArgument, "请检查必填字段和格式")
var missing = status.Error(codes.NotFound, "记录不存在")
var denied = status.Error(codes.PermissionDenied, "无操作权限")

func conflict(s string) error { return status.Error(codes.AlreadyExists, s) }
func marshal(v any) []byte    { b, _ := json.Marshal(v); return b }
func ok(v any) (*R, error)    { return &R{Body: marshal(v)}, nil }
func dbErr(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return missing
	}
	var pe *pq.Error
	if errors.As(e, &pe) {
		switch pe.Code {
		case "23505":
			return conflict("邮箱已注册或岗位已投递")
		case "23503":
			return conflict("已有投递，无法删除")
		}
	}
	if e != nil {
		log.Print(e)
		return status.Error(codes.Internal, "数据库错误")
	}
	return nil
}
func row(s string, args ...any) (*R, error) {
	var b []byte
	e := db.QueryRow(s, args...).Scan(&b)
	return &R{Body: b}, dbErr(e)
}
func list(q *Q, s string, id int64) (*R, error) {
	return row("select json_build_object('page',$3::int,'size',$2::int,'items',coalesce(json_agg(t),'[]')) from ("+s+" order by 1 desc limit $2 offset (($3-1)*$2)) t", id, q.Size, q.Page)
}
func main() {
	var e error
	db, e = sql.Open("postgres", env("DATABASE_URL"))
	if e != nil {
		log.Fatal(e)
	}
	if e = db.Ping(); e != nil {
		log.Fatal(e)
	}
	initStorage()
	l, e := net.Listen("tcp", env("LOGIC_ADDR"))
	if e != nil {
		log.Fatal(e)
	}
	s := grpc.NewServer(grpc.MaxRecvMsgSize(12<<20), grpc.MaxSendMsgSize(32<<20))
	p.RegisterPortalServer(s, server{})
	log.Fatal(s.Serve(l))
}
func auth(q *Q) (*R, error) {
	var v struct{ Email, Password, Role string }
	if json.Unmarshal(q.Body, &v) != nil {
		return nil, bad
	}
	v.Email = strings.ToLower(strings.TrimSpace(v.Email))
	if a, e := mail.ParseAddress(v.Email); e != nil || a.Address != v.Email || len(v.Email) > 254 || len(v.Password) < 8 || len(v.Password) > 72 {
		return nil, bad
	}
	if q.Action == "register" {
		if v.Role != "student" && v.Role != "hr" {
			return nil, bad
		}
		h, e := bcrypt.GenerateFromPassword([]byte(v.Password), bcrypt.DefaultCost)
		if e != nil {
			return nil, bad
		}
		return row("insert into users(email,password_hash,role) values($1,$2,$3) returning json_build_object('id',id,'role',role)", v.Email, string(h), v.Role)
	}
	var id int64
	var hash, role string
	e := db.QueryRow("select id,password_hash,role from users where email=$1", v.Email).Scan(&id, &hash, &role)
	if e != nil && e != sql.ErrNoRows {
		return nil, dbErr(e)
	}
	if e != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(v.Password)) != nil {
		return nil, status.Error(codes.Unauthenticated, "邮箱或密码错误")
	}
	return ok(M{"id": id, "role": role})
}

type Profile struct{ Name, Contact, Education, Experience, Skills string }
type Job struct {
	Title, Company, Location, Description, Requirements string
	Open                                                *bool
}

func (server) Call(ctx context.Context, q *Q) (*R, error) {
	u, j := q.User, q.Job
	if q.Action == "register" || q.Action == "login" {
		return auth(q)
	}
	if u < 1 {
		return nil, denied
	}
	if q.Role == "student" {
		switch q.Action {
		case "jobs":
			return list(q, "select id,title,company,location,description,requirements from jobs where open and $1::bigint>0", u)
		case "job":
			return row("select to_jsonb(j)-'hr_id' from jobs j where open and id=$1", j)
		case "mine":
			return list(q, "select a.id,j.title,j.company,a.job_id,a.created_at,a.status,a.version_id from applications a join jobs j on a.job_id=j.id where a.student_id=$1", u)
		case "resume":
			return row("select json_build_object('draft',r.draft,'current',v.profile,'version',v.id) from users u left join resumes r on r.student_id=u.id left join resume_versions v on v.id=r.current_version_id where u.id=$1", u)
		case "upload":
			return upload(ctx, q)
		case "confirm":
			return confirm(q)
		case "apply":
			return apply(q)
		}
		return nil, denied
	}
	if q.Role != "hr" {
		return nil, denied
	}
	var v Job
	switch q.Action {
	case "own":
		return list(q, "select j.id,title,company,location,description,requirements,open,(select count(*) from applications where job_id=j.id) as count from jobs j where hr_id=$1", u)
	case "create", "edit":
		if json.Unmarshal(q.Body, &v) != nil || strings.TrimSpace(v.Title) == "" || strings.TrimSpace(v.Company) == "" {
			return nil, bad
		}
		args := []any{u, v.Title, v.Company, v.Location, v.Description, v.Requirements}
		if q.Action == "create" {
			return row("insert into jobs(hr_id,title,company,location,description,requirements) values($1,$2,$3,$4,$5,$6) returning to_jsonb(jobs)", args...)
		}
		return row("update jobs set title=$2,company=$3,location=$4,description=$5,requirements=$6 where hr_id=$1 and id=$7 returning to_jsonb(jobs)", append(args, j)...)
	case "delete":
		return row("delete from jobs where hr_id=$1 and id=$2 returning to_jsonb(jobs)", u, j)
	case "status":
		if json.Unmarshal(q.Body, &v) != nil || v.Open == nil {
			return nil, bad
		}
		return row("update jobs set open=$3 where hr_id=$1 and id=$2 returning to_jsonb(jobs)", u, j, *v.Open)
	case "inbox":
		var id int64
		if e := db.QueryRow("select id from jobs where hr_id=$1 and id=$2", u, j).Scan(&id); e != nil {
			return nil, dbErr(e)
		}
		return list(q, "select a.id,a.status,a.created_at,a.version_id,v.profile->>'Name' as name from applications a join resume_versions v on a.version_id=v.id where a.job_id=$1", j)
	case "detail", "analysis":
		fields := "jsonb_build_object('status',case when x.status='running' and x.updated_at<now()-interval '2 minutes' then 'failed' else x.status end,'result',x.result)"
		if q.Action == "detail" {
			fields = "to_jsonb(a)||jsonb_build_object('profile',v.profile)"
		}
		return row("select "+fields+owned+" left join ai_analyses x on x.application_id=a.id "+whereOwned, u, j, q.Application)
	}
	return nil, denied
}

const owned = " from applications a join jobs j on j.id=a.job_id join resume_versions v on v.id=a.version_id "
const whereOwned = " where j.hr_id=$1 and j.id=$2 and a.id=$3"

func apply(q *Q) (*R, error) {
	tx, e := db.Begin()
	if e != nil {
		return nil, dbErr(e)
	}
	defer tx.Rollback()
	var open bool
	if e = tx.QueryRow("select open from jobs where id=$1 for update", q.Job).Scan(&open); e != nil {
		return nil, dbErr(e)
	}
	if !open {
		return nil, conflict("岗位已下架")
	}
	var id int64
	e = tx.QueryRow("insert into applications(job_id,student_id,version_id) select $1,$2,current_version_id from resumes where student_id=$2 and current_version_id is not null returning id", q.Job, q.User).Scan(&id)
	if e == sql.ErrNoRows {
		return nil, conflict("请先确认并保存简历")
	}
	if e != nil {
		return nil, dbErr(e)
	}
	if e = tx.Commit(); e != nil {
		return nil, dbErr(e)
	}
	return ok(M{"id": id})
}
func confirm(q *Q) (*R, error) {
	var v Profile
	if json.Unmarshal(q.Body, &v) != nil || strings.TrimSpace(v.Name) == "" {
		return nil, bad
	}
	tx, e := db.Begin()
	if e != nil {
		return nil, dbErr(e)
	}
	defer tx.Rollback()
	_, e = tx.Exec("insert into resumes(student_id) values($1) on conflict(student_id) do update set student_id=$1", q.User)
	if e != nil {
		return nil, dbErr(e)
	}
	var id int64
	e = tx.QueryRow("insert into resume_versions(student_id,profile,object_key) select r.student_id,$2,coalesce(r.object_key,v.object_key) from resumes r left join resume_versions v on v.id=r.current_version_id where r.student_id=$1 returning id", q.User, string(marshal(v))).Scan(&id)
	if e != nil {
		return nil, dbErr(e)
	}
	_, e = tx.Exec("update resumes set current_version_id=$2,draft=null,object_key=null where student_id=$1", q.User, id)
	if e != nil {
		return nil, dbErr(e)
	}
	if e = tx.Commit(); e != nil {
		return nil, dbErr(e)
	}
	return ok(M{"version": id})
}
