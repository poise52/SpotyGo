package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/devgianlu/go-librespot/daemon"
	"spotygo/internal/domain"
)

const (
	socialConnectCurrentURL   = "https://spclient.wg.spotify.com/social-connect/v2/sessions/current"
	socialConnectSessionsBase = "https://spclient.wg.spotify.com/social-connect/v2/sessions/"
)

var jamHTTPClient = &http.Client{Timeout: 8 * time.Second}

type socialConnectMember struct {
	ID              string `json:"id"`
	Username        string `json:"username"`
	DisplayName     string `json:"display_name"`
	ImageURL        string `json:"image_url"`
	IsControlling   bool   `json:"is_controlling"`
	PlaybackControl string `json:"playbackControl"`
}

type socialConnectSession struct {
	SessionID        string                `json:"session_id"`
	JoinSessionToken string                `json:"join_session_token"`
	JoinSessionURL   string                `json:"join_session_url"`
	SessionOwnerID   string                `json:"session_owner_id"`
	SessionMembers   []socialConnectMember `json:"session_members"`
	IsSessionOwner   bool                  `json:"is_session_owner"`
	Active           bool                  `json:"active"`
	QueueOnlyMode    bool                  `json:"queue_only_mode"`
}

func (c *Client) getAccessToken(ctx context.Context) (string, error) {
	raw, err := c.req.Request(ctx, daemon.ApiRequestTypeToken, nil)
	if err != nil {
		return "", err
	}
	resp, ok := raw.(*daemon.ApiToken)
	if !ok || resp == nil || resp.Token == "" {
		return "", errors.New("empty spotify access token")
	}
	return resp.Token, nil
}

func (c *Client) fetchCurrentJam(ctx context.Context, token string) (*socialConnectSession, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, socialConnectCurrentURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("App-Platform", "OSX")

	resp, err := jamHTTPClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, resp.StatusCode, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.StatusCode, fmt.Errorf("social-connect returned %d", resp.StatusCode)
	}

	var session socialConnectSession
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&session); err != nil {
		return nil, resp.StatusCode, err
	}
	return &session, resp.StatusCode, nil
}

func (c *Client) GetJamInfo(ctx context.Context) (domain.JamInfo, error) {
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return domain.JamInfo{Supported: false, Members: []domain.JamMember{}}, nil
	}

	session, status, err := c.fetchCurrentJam(ctx, token)
	if status == http.StatusNotFound {
		return domain.JamInfo{Active: false, Supported: true, Members: []domain.JamMember{}}, nil
	}
	if err != nil || session == nil {
		return domain.JamInfo{Supported: false, Members: []domain.JamMember{}}, nil
	}

	members := make([]domain.JamMember, 0, len(session.SessionMembers))
	hostName := ""
	for _, m := range session.SessionMembers {
		isHost := m.ID != "" && m.ID == session.SessionOwnerID
		display := strings.TrimSpace(m.DisplayName)
		if display == "" {
			display = m.Username
		}
		if isHost && display != "" {
			hostName = display
		}
		members = append(members, domain.JamMember{
			ID:          m.ID,
			Username:    m.Username,
			DisplayName: display,
			ImageURL:    m.ImageURL,
			IsHost:      isHost,
		})
	}

	joinURL := ""
	if session.JoinSessionToken != "" {
		joinURL = "https://open.spotify.com/socialsession/" + session.JoinSessionToken
	} else if strings.HasPrefix(session.JoinSessionURL, "http://") || strings.HasPrefix(session.JoinSessionURL, "https://") {
		joinURL = session.JoinSessionURL
	}

	return domain.JamInfo{
		Active:       session.Active || session.SessionID != "",
		Supported:    true,
		SessionID:    session.SessionID,
		JoinURL:      joinURL,
		HostName:     hostName,
		Members:      members,
		IsHost:       session.IsSessionOwner,
		AllowControl: !session.QueueOnlyMode,
	}, nil
}

func (c *Client) SetJamControl(ctx context.Context, allow bool) error {
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return fmt.Errorf("fetch token for jam control: %w", err)
	}

	session, _, err := c.fetchCurrentJam(ctx, token)
	if err != nil {
		return fmt.Errorf("fetch current jam: %w", err)
	}
	if session == nil || session.SessionID == "" {
		return errors.New("no active jam session")
	}

	payload, err := json.Marshal(map[string]bool{"queue_only_mode": !allow})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, socialConnectSessionsBase+session.SessionID, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("App-Platform", "OSX")

	resp, err := jamHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("update jam control: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("jam control update rejected (%d)", resp.StatusCode)
	}
	return nil
}

func (c *Client) EndOrLeaveJam(ctx context.Context) error {
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return fmt.Errorf("fetch token for jam exit: %w", err)
	}

	session, _, err := c.fetchCurrentJam(ctx, token)
	if err != nil {
		return fmt.Errorf("fetch current jam: %w", err)
	}
	if session == nil || session.SessionID == "" {
		return errors.New("no active jam session")
	}

	endpoint := socialConnectSessionsBase + session.SessionID
	if !session.IsSessionOwner {
		endpoint += "/leave"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("App-Platform", "OSX")

	resp, err := jamHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("exit jam session: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("jam exit rejected (%d)", resp.StatusCode)
	}
	return nil
}
