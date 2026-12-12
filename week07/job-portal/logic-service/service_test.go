package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProfile(t *testing.T) {
	v := parse("姓名：王一\n教育经历：大学\n项目经历：校园网\n维护服务\n技能：Go")
	if v.Name != "王一" || v.Contact != "" || v.Education != "大学" || v.Experience != "校园网\n维护服务" || v.Skills != "Go" {
		t.Fatal(v)
	}
}
func TestModelValidation(t *testing.T) {
	t.Setenv("MODEL_NAME", "test")
	t.Setenv("MODEL_KEY", "test")
	for _, score := range []int{-1, 0, 100, 101} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			result := M{"score": score, "highlights": []string{"a"}, "gaps": []string{"b"}, "questions": []string{"c"}}
			w.Write(marshal(M{"choices": []M{{"message": M{"content": string(marshal(result))}}}}))
		}))
		t.Setenv("MODEL_URL", srv.URL)
		got := model(M{})
		srv.Close()
		if (got != nil) != (score >= 0 && score <= 100) {
			t.Fatal(score)
		}
	}
}
func TestModelTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		fmt.Fprint(w, "{}")
	}))
	defer srv.Close()
	t.Setenv("MODEL_URL", srv.URL)
	t.Setenv("MODEL_NAME", "test")
	t.Setenv("MODEL_KEY", "test")
	start := time.Now()
	if callModel(M{}, 10*time.Millisecond) != nil || time.Since(start) > 90*time.Millisecond {
		t.Fatal("expected early timeout")
	}
}
