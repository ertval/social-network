package bootstrap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
)

func parseAuditMapList(data any, nestedKeys ...string) []map[string]any {
	switch v := data.(type) {
	case []any:
		var res []map[string]any
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				res = append(res, m)
			}
		}
		return res
	case map[string]any:
		for _, k := range nestedKeys {
			if items, ok := v[k].([]any); ok {
				return parseAuditMapList(items)
			}
		}
	}
	return nil
}

func (e *auditTestEnv) createGroup(t *testing.T, token, title, description string) (string, int, error) {
	t.Helper()

	payload := map[string]string{
		"title":       title,
		"description": description,
	}
	bodyBytes, _ := json.Marshal(payload)

	req, _ := http.NewRequest(http.MethodPost, e.api+"/groups", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("createGroup status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", resp.StatusCode, err
	}
	return result.Data.ID, resp.StatusCode, nil
}

func (e *auditTestEnv) inviteGroupMember(t *testing.T, token, groupID, memberID string) (string, int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"userId": memberID})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/invite", e.api, groupID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("inviteGroupMember status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", resp.StatusCode, err
	}
	return result.Data.ID, resp.StatusCode, nil
}

func (e *auditTestEnv) respondGroupInvite(t *testing.T, token, groupID, action string) (int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"action": action})
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/invite/respond", e.api, groupID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("respondGroupInvite status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) requestGroupJoin(t *testing.T, token, groupID string) (string, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/request", e.api, groupID), bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("requestGroupJoin status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", resp.StatusCode, err
	}
	return result.Data.ID, resp.StatusCode, nil
}

func (e *auditTestEnv) getPendingGroupJoinRequests(t *testing.T, token, groupID string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/groups/%s/requests/pending", e.api, groupID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getPendingGroupJoinRequests status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return parseAuditMapList(result.Data, "data", "requests"), resp.StatusCode, nil
}

func (e *auditTestEnv) respondGroupJoin(t *testing.T, token, requestID, action string) (int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"action": action})
	req, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/groups/requests/%s", e.api, requestID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("respondGroupJoin status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) getGroupMembers(t *testing.T, token, groupID string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/groups/%s/members", e.api, groupID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getGroupMembers status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return parseAuditMapList(result.Data, "data", "members"), resp.StatusCode, nil
}

func (e *auditTestEnv) createGroupPost(t *testing.T, token, groupID, title, content string, imgData []byte, imgName string) (string, int, error) {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", title)
	_ = w.WriteField("content", content)

	if len(imgData) > 0 && imgName != "" {
		part, err := w.CreateFormFile("image", imgName)
		if err != nil {
			return "", 0, err
		}
		if _, err := part.Write(imgData); err != nil {
			return "", 0, err
		}
	}

	if err := w.Close(); err != nil {
		return "", 0, err
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/posts", e.api, groupID), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("createGroupPost status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", resp.StatusCode, err
	}
	return result.Data.ID, resp.StatusCode, nil
}

func (e *auditTestEnv) createGroupPostComment(t *testing.T, token, postID, content string, imgData []byte, imgName string) (string, int, error) {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("content", content)

	if len(imgData) > 0 && imgName != "" {
		part, err := w.CreateFormFile("image", imgName)
		if err != nil {
			return "", 0, err
		}
		if _, err := part.Write(imgData); err != nil {
			return "", 0, err
		}
	}

	if err := w.Close(); err != nil {
		return "", 0, err
	}

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/posts/%s/comments", e.api, postID), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("createGroupPostComment status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", resp.StatusCode, err
	}
	return result.Data.ID, resp.StatusCode, nil
}

func (e *auditTestEnv) getGroupFeed(t *testing.T, token, groupID string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/groups/%s/posts", e.api, groupID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getGroupFeed status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return parseAuditMapList(result.Data, "data", "posts"), resp.StatusCode, nil
}

func (e *auditTestEnv) createGroupEvent(t *testing.T, token, groupID, title, description, scheduledTime string, options []string) (string, []map[string]any, int, error) {
	t.Helper()

	payload := map[string]any{
		"title":       title,
		"description": description,
		"eventDate":   scheduledTime,
		"options":     options,
	}
	bodyBytes, _ := json.Marshal(payload)

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/groups/%s/events", e.api, groupID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", nil, resp.StatusCode, fmt.Errorf("createGroupEvent status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID      string           `json:"id"`
			Options []map[string]any `json:"options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", nil, resp.StatusCode, err
	}
	return result.Data.ID, result.Data.Options, resp.StatusCode, nil
}

func (e *auditTestEnv) respondToEvent(t *testing.T, token, eventID, optionID string) (int, error) {
	t.Helper()

	payload := map[string]string{"response": optionID}
	bodyBytes, _ := json.Marshal(payload)

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/events/%s/respond", e.api, eventID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("respondToEvent status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) listEventRSVPs(t *testing.T, token, eventID string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/events/%s/rsvps", e.api, eventID), nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("listEventRSVPs status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return parseAuditMapList(result.Data, "data", "options"), resp.StatusCode, nil
}

func (e *auditTestEnv) startChat(t *testing.T, token, targetUserID string) (string, int, error) {
	t.Helper()

	payload := map[string]string{"userId": targetUserID}
	bodyBytes, _ := json.Marshal(payload)

	req, _ := http.NewRequest(http.MethodPost, e.api+"/chat/start", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("startChat status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", resp.StatusCode, err
	}
	return result.Data.ID, resp.StatusCode, nil
}
