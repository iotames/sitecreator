package main

import (
	"reflect"
	"testing"
)

func TestOrderCaptureArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "url first with render and proxy",
			args: []string{"https://example.com/", "--render", "--proxy", "http://127.0.0.1:7897", "--out", "data/out"},
			want: []string{"--render", "--proxy", "http://127.0.0.1:7897", "--out", "data/out", "https://example.com/"},
		},
		{
			name: "flags before url",
			args: []string{"--max-pages", "5", "https://example.com/", "--render"},
			want: []string{"--max-pages", "5", "--render", "https://example.com/"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := orderCaptureArgs(tc.args)
			if err != nil {
				t.Fatalf("orderCaptureArgs: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	if _, err := orderCaptureArgs([]string{"--render"}); err == nil {
		t.Fatal("expected error when start URL is missing")
	}
	if _, err := orderCaptureArgs([]string{"--out"}); err == nil {
		t.Fatal("expected error when flag value is missing")
	}
}

func TestOrderAnalyzeArgs(t *testing.T) {
	got, err := orderAnalyzeArgs([]string{"data/captures/example", "--project", "example", "--name", "Example"})
	if err != nil {
		t.Fatalf("orderAnalyzeArgs: %v", err)
	}
	want := []string{"--project", "example", "--name", "Example", "data/captures/example"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := orderAnalyzeArgs([]string{"--out"}); err == nil {
		t.Fatal("expected error when flag value is missing")
	}
}

func TestOrderGenerateArgs(t *testing.T) {
	got, err := orderGenerateArgs([]string{"data/captures/example", "--out", "data/sites/example", "--no-preview"})
	if err != nil {
		t.Fatalf("orderGenerateArgs: %v", err)
	}
	want := []string{"--out", "data/sites/example", "--no-preview", "data/captures/example"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
