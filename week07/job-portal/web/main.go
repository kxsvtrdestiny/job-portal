package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"io"
	"log"
	"net/http"
	"os"
	p "portal/api"
	"strconv"
	"strings"
	"time"
)

var key = []byte(os.Getenv("SESSION_KEY"))
var client p.PortalClient

func sign(s string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}
func main() {
	if len(key) < 32 {
		log.Fatal("SESSION_KEY needs 32 bytes")
	}
	conn, e := grpc.NewClient(os.Getenv("LOGIC_ADDR"), grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDefaultCallOptions(grpc.MaxCallSendMsgSize(12<<20), grpc.MaxCallRecvMsgSize(32<<20)))
	if e != nil {
		log.Fatal(e)
	}
	client = p.NewPortalClient(conn)
	routes := map[string]string{
		"POST /auth/register": "register", "POST /auth/login": "login",
		"GET /student/resume": "resume", "PUT /student/resume": "confirm", "POST /student/resume/file": "upload",
		"GET /student/applications": "mine", "GET /jobs": "jobs", "GET /jobs/{j}": "job", "POST /jobs/{j}/applications": "apply",
		"GET /hr/jobs": "own", "POST /hr/jobs": "create", "PATCH /hr/jobs/{j}": "edit", "DELETE /hr/jobs/{j}": "delete", "PATCH /hr/jobs/{j}/status": "status",
		"GET /hr/jobs/{j}/applications": "inbox", "GET /hr/jobs/{j}/applications/{a}": "detail",
		"GET /hr/jobs/{j}/applications/{a}/analysis": "analysis", "POST /hr/jobs/{j}/applications/{a}/analysis": "analyze"}
	for route, action := range routes {
		http.HandleFunc(strings.Replace(route, " /", " /api/v1/", 1), handler(action))
	}
	s := http.Server{Addr: os.Getenv("WEB_ADDR"), ReadTimeout: 30 * time.Second, WriteTimeout: 100 * time.Second}
	log.Fatal(s.ListenAndServe())
}
func handler(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fail := func(n int, msg string) {
			w.WriteHeader(n)
			json.NewEncoder(w).Encode(map[string]any{"code": n, "message": msg})
		}
		rpcFail := func(e error) {
			s := status.Convert(e)
			n := map[codes.Code]int{codes.InvalidArgument: 400, codes.Unauthenticated: 401, codes.PermissionDenied: 403, codes.NotFound: 404, codes.AlreadyExists: 409, codes.Unimplemented: 415, codes.ResourceExhausted: 413}[s.Code()]
			if n == 0 {
				fail(503, "服务暂不可用")
				return
			}
			fail(n, s.Message())
		}
		q := &p.Request{Action: action, Page: 1, Size: 20}
		auth := action == "register" || action == "login"
		if !auth {
			v := strings.Split(r.Header.Get("Authorization"), ".")
			var exp int64
			if len(v) != 2 || !hmac.Equal([]byte(sign(v[0])), []byte(v[1])) {
				fail(401, "请登录")
				return
			}
			if n, _ := fmt.Sscanf(v[0], "Bearer %d %s %d", &q.User, &q.Role, &exp); n != 3 || exp <= time.Now().Unix() {
				fail(401, "登录已过期")
				return
			}
		}
		for k, d := range map[string]*int64{"j": &q.Job, "a": &q.Application} {
			if s := r.PathValue(k); s != "" {
				id, e := strconv.ParseInt(s, 10, 64)
				if e != nil || id < 1 {
					fail(400, "ID 无效")
					return
				}
				*d = id
			}
		}
		for k, d := range map[string]*int32{"page": &q.Page, "size": &q.Size} {
			if s := r.URL.Query().Get(k); s != "" {
				n, e := strconv.Atoi(s)
				if e != nil || n < 1 || n > 1000000 || k == "size" && n > 100 {
					fail(400, "分页无效")
					return
				}
				*d = int32(n)
			}
		}
		if action == "upload" {
			r.Body = http.MaxBytesReader(w, r.Body, 11<<20)
			f, h, e := r.FormFile("file")
			if e != nil {
				var big *http.MaxBytesError
				if errors.As(e, &big) {
					fail(413, "最大 10 MiB")
				} else {
					fail(400, "请选择文件")
				}
				return
			}
			defer f.Close()
			if h.Size > 10<<20 {
				fail(413, "最大 10 MiB")
				return
			}
			q.Filename = h.Filename
			q.File, e = io.ReadAll(f)
			if e != nil {
				fail(400, "读取失败")
				return
			}
		} else if auth || action == "edit" || action == "create" || action == "status" || action == "confirm" {
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
			if e != nil {
				fail(413, "请求过大")
				return
			}
			if !json.Valid(b) {
				fail(400, "JSON 无效")
				return
			}
			q.Body = b
		}
		if action == "analyze" {
			stream, e := client.Analyze(r.Context(), q)
			if e != nil {
				rpcFail(e)
				return
			}
			started := false
			for {
				m, e := stream.Recv()
				if e != nil {
					if !started {
						rpcFail(e)
					} else if e != io.EOF {
						fmt.Fprint(w, "event: error\ndata: {}\n\n")
					}
					return
				}
				if !started {
					w.Header().Set("Content-Type", "text/event-stream")
					started = true
				}
				fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.Event, m.Body)
				w.(http.Flusher).Flush()
			}
		}
		m, e := client.Call(r.Context(), q)
		if e != nil {
			rpcFail(e)
			return
		}
		if auth {
			var u struct {
				ID   int64
				Role string
			}
			json.Unmarshal(m.Body, &u)
			s := fmt.Sprintf("Bearer %d %s %d", u.ID, u.Role, time.Now().Add(24*time.Hour).Unix())
			json.NewEncoder(w).Encode(map[string]string{"token": s[7:] + "." + sign(s), "role": u.Role})
			return
		}
		w.Write(m.Body)
	}
}
