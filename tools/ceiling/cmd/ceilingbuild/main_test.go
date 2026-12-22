package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStartbenchArgs(t *testing.T) {
	got := strings.Join(startbenchArgs("/d", paths[2], 400, 1, false, ""), " ")
	want := "startbench --rounds 400 --copies 3 --baseline up " +
		"up=/d/fwimg-up info x ham=/d/fwimg-ham info x min=/d/fwimg-min info x bare=/d/bare"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	got = strings.Join(startbenchArgs("/d", paths[3], 10, 3, true, "h"), " ")
	for _, s := range []string{"--runs 3", "--pmu-sudo", "--host h", "up=/d/stamp-up --pretool"} {
		if !strings.Contains(got, s) {
			t.Errorf("%q missing from %s", s, got)
		}
	}
}

func TestProgramsCoverEveryPath(t *testing.T) {
	m := programs()
	if len(m) != 7 {
		t.Errorf("want 7 programs, got %d", len(m))
	}
	for _, p := range paths {
		for _, v := range variants {
			if _, ok := m[p.Pilot+"-"+v]; !ok {
				t.Errorf("%s: no program %s-%s", p.Name, p.Pilot, v)
			}
		}
	}
}

func TestOutRequired(t *testing.T) {
	c := RootCmd()
	var b bytes.Buffer
	c.SetOut(&b)
	c.SetErr(&b)
	c.SetArgs(nil)
	if err := c.Execute(); err == nil || !strings.Contains(err.Error(), "--out") {
		t.Errorf("want a refusal naming --out, got %v", err)
	}
}
