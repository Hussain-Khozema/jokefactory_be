package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"jokefactory/src/app/http/dto"
	"jokefactory/src/app/http/response"
	"jokefactory/src/app/middleware"
	"jokefactory/src/core/usecase"
)

// RoundHandler handles round-related endpoints.
type RoundHandler struct {
	roundService *usecase.RoundService
}

func NewRoundHandler(roundService *usecase.RoundService) *RoundHandler {
	return &RoundHandler{roundService: roundService}
}

func (h *RoundHandler) Active(c *gin.Context) {
	practice, err := h.roundService.Practice(c.Request.Context())
	if err != nil {
		response.FromDomainError(c, err, middleware.GetRequestID(c))
		return
	}
	rounds, err := h.roundService.List(c.Request.Context())
	if err != nil {
		response.FromDomainError(c, err, middleware.GetRequestID(c))
		return
	}

	out := make([]dto.PublicRound, 0, len(rounds))
	for i := range rounds {
		out = append(out, dto.ToPublicRound(&rounds[i]))
	}

	body := gin.H{"rounds": out}
	if practice != nil {
		// Beside the rounds, never in them: nothing that lists rounds counts it.
		body["practice"] = dto.ToPracticeRound(practice, time.Now())
	}
	response.OK(c, body)
}

func (h *RoundHandler) TeamSummary(c *gin.Context) {
	roundID, err := strconv.ParseInt(c.Param("round_id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid round id", middleware.GetRequestID(c))
		return
	}
	teamID, err := strconv.ParseInt(c.Param("team_id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid team id", middleware.GetRequestID(c))
		return
	}

	summary, err := h.roundService.TeamSummary(c.Request.Context(), roundID, teamID)
	if err != nil {
		response.FromDomainError(c, err, middleware.GetRequestID(c))
		return
	}
	body := gin.H{
		"team": gin.H{
			"id":   summary.Team.ID,
			"name": summary.Team.Name,
		},
		"round_id":            summary.RoundID,
		"rank":                summary.Rank,
		"points":              summary.Points,
		"profit":              summary.Profit,
		"balance":             summary.Balance,
		"total_sales":         summary.TotalSales,
		"performance_label":   summary.Performance,
		"unsold_jokes":        summary.UnsoldJokes,
		"sold_jokes_count":    summary.SoldJokesCount,
		"batches_created":     summary.BatchesCreated,
		"batches_processed":   summary.BatchesProcessed,
		"published_jokes":     summary.PublishedJokes,
		"discarded_jokes":     summary.DiscardedJokes,
		"unprocessed_batches": summary.UnprocessedBatches,
		// Added alongside the existing keys, never instead of them: the screens
		// that work today still read published_jokes / discarded_jokes.
		"jokes_created":   summary.JokesCreated,
		"jokes_published": summary.JokesPublished,
	}
	// LEAN rounds only: a CLASSIC summary has no "lean" key at all.
	if summary.Lean != nil {
		body["lean"] = summary.Lean
	}
	response.OK(c, body)
}

// TeamLeanCharts serves GET /v1/rounds/:round_id/teams/:team_id/lean-charts:
// that team's lean charts and the anonymous class average, never another
// team's rows. Same access as TeamSummary. 409 NOT_LEAN_ROUND for a CLASSIC
// round; 404 for an unknown round or team.
func (h *RoundHandler) TeamLeanCharts(c *gin.Context) {
	roundID, err := strconv.ParseInt(c.Param("round_id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid round id", middleware.GetRequestID(c))
		return
	}
	teamID, err := strconv.ParseInt(c.Param("team_id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "invalid team id", middleware.GetRequestID(c))
		return
	}
	charts, err := h.roundService.TeamLeanCharts(c.Request.Context(), roundID, teamID)
	if err != nil {
		_ = c.Error(err)
		response.FromDomainError(c, err, middleware.GetRequestID(c))
		return
	}
	response.OK(c, charts)
}
