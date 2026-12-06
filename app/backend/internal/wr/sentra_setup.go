package wr

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// SentraSetup registers wreview in SENTRA (idempotent): public PKCE service, redirect URIs,
// permission "review" and role "reviewer". Reviewers must be given that role in SENTRA.
// Usage: server sentra-setup   (needs SENTRA_URL, SENTRA_API_KEY, APP_URL)
// Not run against a live SENTRA yet: the admin API calls are ported from dnotes sentra-setup.ts.
func SentraSetup(c Config) error {
	if c.SentraURL == "" || c.SentraAPIKey == "" {
		return errors.New("set SENTRA_URL and SENTRA_API_KEY first")
	}
	admin := func(method, path string, in, out any) error {
		var body io.Reader
		if in != nil {
			b, _ := json.Marshal(in)
			body = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, c.SentraURL+path, body)
		req.Header.Set("Authorization", "Bearer "+c.SentraAPIKey)
		req.Header.Set("Content-Type", "application/json")
		res, err := hc.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode >= 400 {
			return fmt.Errorf("SENTRA %s %s: %d", method, path, res.StatusCode)
		}
		if out == nil {
			return nil
		}
		return json.NewDecoder(res.Body).Decode(out)
	}
	type svc struct {
		ID           string   `json:"id"`
		ServiceID    string   `json:"serviceId"`
		RedirectURIs []string `json:"redirectUris"`
	}
	type detail struct {
		Service struct {
			svc
			IsActive       bool `json:"isActive"`
			IsConfidential bool `json:"isConfidential"`
		} `json:"service"`
		Roles []struct {
			ID            string   `json:"id"`
			Name          string   `json:"name"`
			PermissionIDs []string `json:"permissionIds"`
		} `json:"roles"`
		Permissions []struct{ ID, Name string } `json:"permissions"`
	}
	wanted := []string{c.AppURL + "/auth/callback", c.AppURL + "/"}

	var list struct {
		Services []svc `json:"services"`
	}
	if err := admin("GET", "/api/admin/services", nil, &list); err != nil {
		return err
	}
	var cur *svc
	for i := range list.Services {
		if list.Services[i].ServiceID == c.SentraClientID {
			cur = &list.Services[i]
		}
	}
	if cur == nil {
		var res struct {
			Service svc `json:"service"`
		}
		err := admin("POST", "/api/admin/services", map[string]any{"serviceId": c.SentraClientID, "name": "wreview", "description": "Review dashboard for agent-submitted tasks and RFCs", "redirectUris": wanted, "isConfidential": false}, &res)
		if err != nil {
			return err
		}
		cur = &res.Service
		fmt.Println("created service", c.SentraClientID)
	} else {
		merged := append([]string{}, cur.RedirectURIs...)
		for _, w := range wanted {
			if !contains(merged, w) {
				merged = append(merged, w)
			}
		}
		if len(merged) != len(cur.RedirectURIs) {
			if err := admin("PATCH", "/api/admin/services/"+cur.ID, map[string]any{"redirectUris": merged}, nil); err != nil {
				return err
			}
			fmt.Println("updated redirect URIs")
		}
	}
	load := func() (d detail, err error) { err = admin("GET", "/api/admin/services/"+cur.ID, nil, &d); return }
	d, err := load()
	if err != nil {
		return err
	}
	if d.Service.IsConfidential {
		fmt.Println("warning: service is confidential; wreview signs in as a public PKCE client")
	}
	if !d.Service.IsActive {
		fmt.Println("warning: service is disabled in SENTRA; sign-in will fail")
	}
	permID := ""
	for _, p := range d.Permissions {
		if p.Name == permReview {
			permID = p.ID
		}
	}
	if permID == "" {
		if err := admin("POST", "/api/admin/services/"+cur.ID+"/permissions", map[string]string{"name": permReview, "description": "wreview: review documents"}, nil); err != nil {
			return err
		}
		if d, err = load(); err != nil {
			return err
		}
		for _, p := range d.Permissions {
			if p.Name == permReview {
				permID = p.ID
			}
		}
		fmt.Println("created permission", permReview)
	}
	role := map[string]any{"name": "reviewer", "description": "wreview reviewer", "isDefault": false, "permissionIds": []string{permID}}
	found := false
	for _, r := range d.Roles {
		if r.Name == "reviewer" {
			found = true
			if !(len(r.PermissionIDs) == 1 && r.PermissionIDs[0] == permID) {
				if err := admin("PATCH", "/api/admin/services/"+cur.ID+"/roles/"+r.ID, map[string]any{"isDefault": false, "permissionIds": []string{permID}}, nil); err != nil {
					return err
				}
				fmt.Println("updated role reviewer")
			}
		}
	}
	if !found {
		if err := admin("POST", "/api/admin/services/"+cur.ID+"/roles", role, nil); err != nil {
			return err
		}
		fmt.Println("created role reviewer")
	}
	fmt.Printf("done. Give people the role \"reviewer\" in the %s service in SENTRA. Sign-in: %s\n", c.SentraClientID, c.AppURL)
	return nil
}
