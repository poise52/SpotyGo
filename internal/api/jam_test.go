package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type jamServer struct {
	session  string
	status   int
	refusal  int
	requests []string
}

func (s *jamServer) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path == "/social-connect/v2/sessions/current" {
		return reply(s.status, s.session, ""), nil
	}
	body := ""
	if r.Body != nil {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		body = string(raw)
	}
	s.requests = append(s.requests, strings.TrimSpace(r.Method+" "+strings.TrimPrefix(r.URL.Path, "/social-connect/v2/sessions/")+" "+body))
	return reply(s.refusal, "", ""), nil
}

func newJamClient(t *testing.T, server *jamServer) *Client {
	t.Helper()
	original := jamHTTPClient
	jamHTTPClient = &http.Client{Transport: server}
	t.Cleanup(func() { jamHTTPClient = original })
	return newFakeClient(nil)
}

const hostedJam = `{"session_id":"s1","join_session_token":"token","session_owner_id":"me","is_session_owner":true,"queue_only_mode":true,
	"session_members":[{"id":"me","username":"me","display_name":" Host "},{"id":"guest","username":"guest"}]}`

func TestJamDescribesItsMembers(t *testing.T) {
	client := newJamClient(t, &jamServer{status: http.StatusOK, session: hostedJam})
	info, err := client.GetJamInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !info.Active || !info.Supported || !info.IsHost || info.AllowControl || info.HostName != "Host" ||
		info.JoinURL != "https://open.spotify.com/socialsession/token" {
		t.Fatalf("unexpected jam: %+v", info)
	}
	if len(info.Members) != 2 || !info.Members[0].IsHost || info.Members[1].IsHost || info.Members[1].DisplayName != "guest" {
		t.Fatalf("unexpected members: %+v", info.Members)
	}
}

func TestJamLinkMustBeAWebAddress(t *testing.T) {
	for link, want := range map[string]string{
		"https://spotify.link/x": "https://spotify.link/x",
		"javascript:alert(1)":    "",
		"spotify:socialsession":  "",
	} {
		client := newJamClient(t, &jamServer{status: http.StatusOK, session: `{"session_id":"s1","join_session_url":"` + link + `"}`})
		info, err := client.GetJamInfo(t.Context())
		if err != nil || info.JoinURL != want {
			t.Fatalf("%s became %q, %v", link, info.JoinURL, err)
		}
	}
}

func TestMissingJamIsNotAnError(t *testing.T) {
	for name, tc := range map[string]struct {
		server    jamServer
		supported bool
	}{
		"nobody listens":  {jamServer{status: http.StatusNotFound}, true},
		"service is down": {jamServer{status: http.StatusBadGateway}, false},
		"damaged answer":  {jamServer{status: http.StatusOK, session: `{"session_id":`}, false},
	} {
		t.Run(name, func(t *testing.T) {
			client := newJamClient(t, &tc.server)
			info, err := client.GetJamInfo(t.Context())
			if err != nil || info.Active || info.Supported != tc.supported || info.Members == nil {
				t.Fatalf("got %+v, %v", info, err)
			}
			if client.SetJamControl(t.Context(), true) == nil || client.EndOrLeaveJam(t.Context()) == nil {
				t.Fatal("a missing jam was changed")
			}
			if len(tc.server.requests) != 0 {
				t.Fatalf("unexpected requests: %v", tc.server.requests)
			}
		})
	}
}

func TestJamCommands(t *testing.T) {
	leave := func(c *Client) error { return c.EndOrLeaveJam(t.Context()) }
	allow := func(c *Client) error { return c.SetJamControl(t.Context(), true) }
	for name, tc := range map[string]struct {
		session string
		run     func(*Client) error
		want    string
	}{
		"host ends":     {hostedJam, leave, "DELETE s1"},
		"guest leaves":  {`{"session_id":"s2"}`, leave, "DELETE s2/leave"},
		"control opens": {hostedJam, allow, `PUT s1 {"queue_only_mode":false}`},
	} {
		t.Run(name, func(t *testing.T) {
			server := &jamServer{status: http.StatusOK, session: tc.session, refusal: http.StatusNoContent}
			client := newJamClient(t, server)
			if err := tc.run(client); err != nil {
				t.Fatal(err)
			}
			server.refusal = http.StatusForbidden
			if err := tc.run(client); err == nil {
				t.Fatal("a refusal was reported as success")
			}
			if len(server.requests) != 2 || server.requests[0] != tc.want {
				t.Fatalf("got %v, want %q", server.requests, tc.want)
			}
		})
	}
}
