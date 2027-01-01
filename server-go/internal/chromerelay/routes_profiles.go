package chromerelay

import (
	"errors"
	"net/http"
	"strings"

	"github.com/yetone/alma/server-go/internal/httpx"
	"github.com/yetone/alma/server-go/internal/jsonx"
)

func profileErrResp(w http.ResponseWriter, r *http.Request, err error) error {
	var pe *ProfileError
	if errors.As(err, &pe) {
		status := http.StatusConflict
		if pe.Code == CodeProfileNotFound {
			status = http.StatusNotFound
		} else if pe.Code == CodeProfileNotAllowed || pe.Code == CodeTabGrantScopeDenied {
			status = http.StatusForbidden
		}
		o := jsonx.NewObject()
		o.Set("error", pe.Message)
		o.Set("code", pe.Code)
		if len(pe.Candidates) > 0 {
			arr := make([]any, 0, len(pe.Candidates))
			for _, c := range pe.Candidates {
				arr = append(arr, c.toJSON())
			}
			o.Set("candidates", arr)
		}
		httpx.JSON(w, r, status, o)
		return nil
	}
	return fail(w, r, http.StatusInternalServerError, err, "Chrome Relay profile error")
}

func (h *Hub) listProfiles(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	if _, ok := reqBody(r, body, over); !ok {
		return httpx.ErrDefer
	}
	h.mu.Lock()
	profiles := h.profilesArrayLocked()
	defID := h.defaultProfileIDLocked()
	prefs := jsonx.NewObject()
	for k, v := range h.sitePrefs {
		prefs.Set(k, v)
	}
	h.mu.Unlock()
	o := jsonx.NewObject()
	o.Set("profiles", profiles)
	if defID != "" {
		o.Set("defaultProfileId", defID)
	}
	o.Set("sitePrefs", prefs)
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) renameProfileRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	id, _ := field(b, "profileId").(string)
	name, _ := field(b, "name").(string)
	if strings.TrimSpace(id) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "profileId is required")
		return nil
	}
	view, err := h.RenameProfile(id, name)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	o := jsonx.NewObject()
	o.Set("profile", view.toJSON())
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) allowProfileRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	id, _ := field(b, "profileId").(string)
	if strings.TrimSpace(id) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "profileId is required")
		return nil
	}
	allowed := field(b, "allowed") == true
	view, err := h.SetProfileAllowed(id, allowed)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	o := jsonx.NewObject()
	o.Set("profile", view.toJSON())
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) defaultProfileRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	id, _ := field(b, "profileId").(string)
	if strings.TrimSpace(id) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "profileId is required")
		return nil
	}
	view, err := h.SetDefaultProfile(id)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	o := jsonx.NewObject()
	o.Set("profile", view.toJSON())
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) disconnectProfileRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	id, _ := field(b, "profileId").(string)
	if strings.TrimSpace(id) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "profileId is required")
		return nil
	}
	if err := h.DisconnectProfile(id); err != nil {
		return profileErrResp(w, r, err)
	}
	o := jsonx.NewObject()
	o.Set("success", true)
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) sitePrefRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	host, _ := field(b, "host").(string)
	profileID, _ := field(b, "profileId").(string)
	prefs, err := h.SetSitePref(host, profileID)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	po := jsonx.NewObject()
	for k, v := range prefs {
		po.Set(k, v)
	}
	o := jsonx.NewObject()
	o.Set("sitePrefs", po)
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) discoverRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	query, _ := field(b, "query").(string)
	rawURL, _ := field(b, "url").(string)
	profile, _ := field(b, "profileId").(string)
	if profile == "" {
		profile, _ = field(b, "profile").(string)
	}
	cands, err := h.DiscoverTabs(query, rawURL, profile)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	arr := make([]any, 0, len(cands))
	for _, c := range cands {
		arr = append(arr, c.toJSON())
	}
	o := jsonx.NewObject()
	o.Set("candidates", arr)
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) bindRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	session, _ := field(b, "session").(string)
	if session == "" {
		session = r.Header.Get("X-Alma-Thread-Id")
	}
	profile, _ := field(b, "profileId").(string)
	if profile == "" {
		profile, _ = field(b, "profile").(string)
	}
	if strings.TrimSpace(profile) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "profileId is required")
		return nil
	}
	rawURL, _ := field(b, "url").(string)
	binding, err := h.BindSession(session, profile, field(b, "tabId"), rawURL)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	bo := jsonx.NewObject()
	bo.Set("session", binding.Session)
	bo.Set("profileId", binding.ProfileID)
	setDef(bo, "tabId", binding.TabID)
	if binding.URL != "" {
		bo.Set("url", binding.URL)
	}
	o := jsonx.NewObject()
	o.Set("binding", bo)
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) unbindRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	session, _ := field(b, "session").(string)
	if session == "" {
		session = r.Header.Get("X-Alma-Thread-Id")
	}
	h.UnbindSession(session)
	o := jsonx.NewObject()
	o.Set("success", true)
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) listGrantsRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	if _, ok := reqBody(r, body, over); !ok {
		return httpx.ErrDefer
	}
	session, _ := queryParam(r.RequestURI, "session")
	profileID, _ := queryParam(r.RequestURI, "profileId")
	grants := h.ListTabGrants(session, profileID)
	arr := make([]any, 0, len(grants))
	for i := range grants {
		arr = append(arr, grants[i].toJSON())
	}
	o := jsonx.NewObject()
	o.Set("grants", arr)
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) requestGrantRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	session, _ := field(b, "session").(string)
	if session == "" {
		session = r.Header.Get("X-Alma-Thread-Id")
	}
	profileID, _ := field(b, "profileId").(string)
	if profileID == "" {
		profileID, _ = field(b, "profile").(string)
	}
	tabID, okTab := field(b, "tabId").(float64)
	if strings.TrimSpace(profileID) == "" || !okTab {
		httpx.Error(w, r, http.StatusBadRequest, "profileId and tabId are required")
		return nil
	}
	rawURL, _ := field(b, "url").(string)
	title, _ := field(b, "title").(string)
	var scope []string
	if arr, ok := field(b, "scope").([]any); ok {
		for _, v := range arr {
			if s, ok := v.(string); ok {
				scope = append(scope, s)
			}
		}
	}
	g, err := h.RequestTabGrant(session, profileID, tabID, rawURL, title, scope)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	o := jsonx.NewObject()
	o.Set("grant", g.toJSON())
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) approveGrantRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	id, _ := field(b, "grantId").(string)
	if strings.TrimSpace(id) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "grantId is required")
		return nil
	}
	g, err := h.ApproveTabGrant(id)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	o := jsonx.NewObject()
	o.Set("grant", g.toJSON())
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}

func (h *Hub) revokeGrantRoute(w http.ResponseWriter, r *http.Request, body []byte, over bool) error {
	b, ok := reqBody(r, body, over)
	if !ok {
		return httpx.ErrDefer
	}
	id, _ := field(b, "grantId").(string)
	if strings.TrimSpace(id) == "" {
		httpx.Error(w, r, http.StatusBadRequest, "grantId is required")
		return nil
	}
	reason, _ := field(b, "reason").(string)
	g, err := h.RevokeTabGrant(id, reason)
	if err != nil {
		return profileErrResp(w, r, err)
	}
	o := jsonx.NewObject()
	o.Set("grant", g.toJSON())
	httpx.JSON(w, r, http.StatusOK, o)
	return nil
}
