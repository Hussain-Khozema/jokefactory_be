package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"jokefactory/src/app/server"
	"jokefactory/src/core/domain"
	"jokefactory/src/infra/config"
)

// The hidden topics are for the instructor alone.
func TestTopicDemandRoute(t *testing.T) {
	st, instructor := leanChartsStore(t)
	st.Ideals[1] = domain.IdealProfile{domain.DimTopic: "Work|Animals|Food"}
	student, err := st.CreateUser(context.Background(), "Ann_Bo")
	if err != nil {
		t.Fatal(err)
	}
	h := server.New(&config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)), st, nil, nil).Router()

	const path = "/v1/instructor/rounds/1/topic-demand"
	if code, _ := leanChartsGet(t, h, path, 0); code != http.StatusUnauthorized {
		t.Fatalf("without a user: %d; want 401", code)
	}
	if code, body := leanChartsGet(t, h, path, student.ID); code == http.StatusOK {
		t.Fatalf("a student read the hidden topics: %v", body)
	}
	code, body := leanChartsGet(t, h, path, instructor)
	if code != http.StatusOK {
		t.Fatalf("instructor: %d %v", code, body)
	}
	if topics := body["data"].(map[string]any)["topics"].([]any); len(topics) != 3 || topics[0].(map[string]any)["share"].(float64) != 50 {
		t.Fatalf("topics %v; want three, the first at 50", topics)
	}
	if code, _ := leanChartsGet(t, h, "/v1/instructor/rounds/99/topic-demand", instructor); code != http.StatusNotFound {
		t.Fatalf("unknown round: %d; want 404", code)
	}
}
