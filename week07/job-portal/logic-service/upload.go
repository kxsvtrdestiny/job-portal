package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/ledongthuc/pdf"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var storage *s3.Client
var bucket = aws.String(env("S3_BUCKET"))

func initStorage() {
	storage = s3.New(s3.Options{Region: "us-east-1", BaseEndpoint: aws.String(env("S3_ENDPOINT")), UsePathStyle: true, Credentials: credentials.NewStaticCredentialsProvider(env("S3_ACCESS_KEY"), env("S3_SECRET_KEY"), "")})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, e := storage.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: bucket}); e != nil {
		if _, e = storage.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: bucket}); e != nil {
			log.Fatal(e)
		}
	}
}
func extract(b []byte, ext string) string {
	r := bytes.NewReader(b)
	if ext == ".pdf" && bytes.HasPrefix(b, []byte("%PDF-")) {
		d, e := pdf.NewReader(r, r.Size())
		if e != nil || d.NumPage() > 100 {
			return ""
		}
		t, e := d.GetPlainText()
		if e != nil {
			return ""
		}
		out, _ := io.ReadAll(io.LimitReader(t, 60000))
		return string(out)
	}
	if ext != ".docx" {
		return ""
	}
	z, e := zip.NewReader(r, r.Size())
	if e != nil {
		return ""
	}
	if _, e = z.Open("[Content_Types].xml"); e != nil {
		return ""
	}
	f, e := z.Open("word/document.xml")
	if e != nil {
		return ""
	}
	defer f.Close()
	decoder := xml.NewDecoder(io.LimitReader(f, 4<<20))
	var out strings.Builder
	doc := false
	for {
		tok, e := decoder.Token()
		if e == io.EOF && doc {
			return out.String()
		}
		if e != nil {
			return ""
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if v.Name.Local == "document" && strings.Contains(v.Name.Space, "wordprocessingml") {
				doc = true
			}
			if v.Name.Local == "t" {
				var t string
				if decoder.DecodeElement(&t, &v) != nil {
					return ""
				}
				out.WriteString(t)
			}
		case xml.EndElement:
			if v.Name.Local == "p" {
				out.WriteString("\n")
			}
		}
	}
}

var contactPattern = regexp.MustCompile("(@|1[3-9][0-9]{9})")

func parse(t string) Profile {
	var v Profile
	var field *string
	for _, line := range strings.Split(t, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, val, found := strings.Cut(strings.Replace(line, "：", ":", 1), ":")
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "姓名", "name":
			field = &v.Name
		case "联系方式", "手机", "电话", "邮箱", "email", "contact", "phone":
			field = &v.Contact
		case "教育经历", "教育背景", "education":
			field = &v.Education
		case "项目经历", "实习经历", "项目或实习经历", "experience", "projects":
			field = &v.Experience
		case "技能", "专业技能", "skills":
			field = &v.Skills
		default:
			if contactPattern.MatchString(line) {
				v.Contact = strings.TrimSpace(v.Contact + " " + line)
				continue
			}
			if field == nil {
				if len([]rune(line)) < 20 && v.Name == "" {
					v.Name = line
					continue
				}
				field = &v.Experience
			}
			val = line
			found = true
		}
		if found {
			*field = strings.TrimSpace(*field + "\n" + val)
		}
	}
	return v
}
func upload(ctx context.Context, q *Q) (*R, error) {
	ext := strings.ToLower(filepath.Ext(q.Filename))
	if len(q.File) > 10<<20 {
		return nil, status.Error(codes.ResourceExhausted, "最大 10 MiB")
	}
	if ext != ".pdf" && ext != ".docx" {
		return nil, status.Error(codes.Unimplemented, "仅支持 PDF、DOCX")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/proc/self/exe", "extract", ext)
	cmd.Stdin = bytes.NewReader(q.File)
	out, e := cmd.Output()
	if e != nil || len(out) > 60000 || len(bytes.TrimSpace(out)) == 0 {
		return nil, status.Error(codes.InvalidArgument, "无法提取文本，请重传或手填简历")
	}
	v := parse(string(out))
	b := make([]byte, 20)
	rand.Read(b)
	key := aws.String(hex.EncodeToString(b) + ext)
	_, e = storage.PutObject(ctx, &s3.PutObjectInput{Bucket: bucket, Key: key, Body: bytes.NewReader(q.File)})
	if e != nil {
		return nil, status.Error(codes.Unavailable, "上传失败")
	}
	_, e = db.Exec("insert into resumes(student_id,draft,object_key) values($1,$2,$3) on conflict(student_id) do update set draft=$2,object_key=$3", q.User, string(marshal(v)), *key)
	if e != nil {
		storage.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: bucket, Key: key})
		return nil, dbErr(e)
	}
	return ok(v)
}
func init() {
	if len(os.Args) == 3 && os.Args[1] == "extract" {
		b, _ := io.ReadAll(os.Stdin)
		io.WriteString(os.Stdout, extract(b, os.Args[2]))
		os.Exit(0)
	}
}
