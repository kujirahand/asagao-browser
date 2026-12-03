package dom

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseMetaRefresh(t *testing.T) {
	for _, tc := range []struct {
		raw, url string
		delay    time.Duration
		ok       bool
	}{
		{"0;URL=index.php", "index.php", 0, true},
		{" 2 ; uRl = 'next.html?x=1;y=2#part' ", "next.html?x=1;y=2#part", 2 * time.Second, true},
		{"4.9, next.html", "next.html", 4 * time.Second, true},
		{".5; URL=\"/next\"", "/next", 0, true},
		{"15", "", 15 * time.Second, true},
		{"1 ; urlish.html", "urlish.html", time.Second, true},
		{"", "", 0, false},
		{"-1; URL=next.html", "", 0, false},
		{"1bogus", "", 0, false},
		{"9223372037; URL=next.html", "", 0, false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			got, ok := parseMetaRefresh(tc.raw)
			if ok != tc.ok || got.Delay != tc.delay || got.URL != tc.url {
				t.Errorf("got %+v, %v; want %v, %q, %v", got, ok, tc.delay, tc.url, tc.ok)
			}
		})
	}
}

func TestDocumentMetaRefreshes(t *testing.T) {
	html := "<head>" +
		"<meta name=refresh content='0; ignored-name'>" +
		"<META HTTP-EQUIV='REFRESH' CONTENT='0;URL=index.php?x=1&amp;y=2'>" +
		"<meta http-equiv=refresh content=nonsense>" +
		"<template><meta http-equiv=refresh content='0; ignored-template'></template>" +
		"<noscript><meta http-equiv=refresh content='1; fallback'></noscript>" +
		"</head><body><meta http-equiv=refresh content='2; body'>"
	doc, err := Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	want := []MetaRefresh{
		{URL: "index.php?x=1&y=2"},
		{URL: "fallback", Delay: time.Second, InNoscript: true},
		{URL: "body", Delay: 2 * time.Second},
	}
	if !slices.Equal(doc.MetaRefreshes, want) {
		t.Errorf("got %+v; want %+v", doc.MetaRefreshes, want)
	}
}
