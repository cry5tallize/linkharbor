package kuaishou

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/sign"
)

// Me is the account the current cookie belongs to.
type Me struct {
	// Source is the site that answered: "live" or "www".
	Source string `json:"source"`
	// ID is the account id as reported by that site.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Avatar is the profile picture URL.
	Avatar string `json:"avatar,omitempty"`
	// EID and UserID are only reported by the www profile.
	EID    string `json:"eid,omitempty"`
	UserID string `json:"user_id,omitempty"`
}

// loginExpiredResult is the code the live userinfo endpoint returns inside
// kshellBalance when the session behind the cookie is no longer valid.
const loginExpiredResult = 6001

// WhoAmI resolves the account the current cookie belongs to.
//
// The live site is asked first because a live-only cookie is common, and its
// endpoint is a cheap POST with no signature. When it reports an expired
// session the www profile is tried, since that endpoint needs the separate www
// tickets.
func (c *Client) WhoAmI(ctx context.Context) (*Me, error) {
	live, liveErr := c.LiveMe(ctx)
	if liveErr == nil {
		return live, nil
	}
	www, wwwErr := c.Profile(ctx)
	if wwwErr == nil {
		return www, nil
	}
	return nil, errors.Join(liveErr, wwwErr)
}

// LiveMe asks the live site who the cookie belongs to.
//
// POST /live_api/baseuser/userinfo with an empty JSON body. The path is not on
// the signature whitelist, so only the session authenticates it.
func (c *Client) LiveMe(ctx context.Context) (*Me, error) {
	body, err := c.liveMeRaw(ctx)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Data struct {
			OwnerInfo struct {
				ID     string `json:"id"`
				Name   string `json:"name"`
				Avatar string `json:"avatar"`
			} `json:"ownerInfo"`
			KshellBalance struct {
				Result   int    `json:"result"`
				ErrorMsg string `json:"error_msg"`
			} `json:"kshellBalance"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("kuaishou: decode live user info: %w", err)
	}
	if envelope.Data.KshellBalance.Result == loginExpiredResult {
		message := strings.TrimSpace(envelope.Data.KshellBalance.ErrorMsg)
		if message == "" {
			message = "session expired"
		}
		return nil, fmt.Errorf("%w: live session rejected the cookie: %s", ErrLoginRequired, message)
	}
	owner := envelope.Data.OwnerInfo
	if owner.ID == "" {
		return nil, fmt.Errorf("%w: the live endpoint returned no account for this cookie", ErrLoginRequired)
	}
	return &Me{Source: "live", ID: owner.ID, Name: owner.Name, Avatar: owner.Avatar}, nil
}

// Profile asks the www site who the cookie belongs to.
//
// GET /rest/v/profile/get is on the www signature whitelist and needs the www
// session tickets, so a live-only cookie fails here with code 109.
func (c *Client) Profile(ctx context.Context) (*Me, error) {
	response, err := c.do(ctx, requestSpec{
		method:  "GET",
		base:    wwwOrigin,
		path:    "/rest/v/profile/get",
		kind:    kindXHR,
		referer: wwwOrigin + "/new-reco",
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Result       int    `json:"result"`
		UserName     string `json:"userName"`
		UserHead     string `json:"userHead"`
		EID          string `json:"eid"`
		UserDefineID string `json:"userDefineId"`
		UserID       Count  `json:"userId"`
	}
	if err := json.Unmarshal(response.Body, &payload); err != nil {
		return nil, fmt.Errorf("kuaishou: decode profile: %w", err)
	}
	if payload.Result == resultLoginRequired {
		return nil, fmt.Errorf("%w: /rest/v/profile/get answered 109; the cookie carries no www session "+
			"(kuaishou.server.webday7_st and _ph)", ErrLoginRequired)
	}
	if payload.Result != 0 && payload.Result != 1 {
		return nil, fmt.Errorf("kuaishou: /rest/v/profile/get returned result=%d: %s",
			payload.Result, snippet(response.Body))
	}
	eid := payload.EID
	if eid == "" {
		eid = payload.UserDefineID
	}
	if payload.UserName == "" && eid == "" {
		return nil, fmt.Errorf("%w: the www endpoint returned no account for this cookie", ErrLoginRequired)
	}
	me := &Me{
		Source: "www",
		ID:     eid,
		Name:   payload.UserName,
		Avatar: payload.UserHead,
		EID:    eid,
	}
	if payload.UserID != 0 {
		me.UserID = strconv.FormatInt(int64(payload.UserID), 10)
	}
	return me, nil
}

// liveMeRaw asks the live site who the current cookie belongs to.
func (c *Client) liveMeRaw(ctx context.Context) ([]byte, error) {
	response, err := c.do(ctx, requestSpec{
		method:   "POST",
		path:     "/live_api/baseuser/userinfo",
		body:     sign.Object{},
		sendBody: true,
		kind:     kindXHR,
		referer:  origin + "/",
	})
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}
