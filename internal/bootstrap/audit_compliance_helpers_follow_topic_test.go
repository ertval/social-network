package bootstrap

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"testing"
)

func (e *auditTestEnv) followUser(t *testing.T, token, targetID string) (string, int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"targetId": targetID})
	req, _ := http.NewRequest(http.MethodPost, e.api+"/follow", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("followUser status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", resp.StatusCode, err
	}
	return result.Data.Status, resp.StatusCode, nil
}

func (e *auditTestEnv) acceptFollow(t *testing.T, token, followerID string) (int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"followerId": followerID})
	req, _ := http.NewRequest(http.MethodPost, e.api+"/follow/accept", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("acceptFollow status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) declineFollow(t *testing.T, token, followerID string) (int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"followerId": followerID})
	req, _ := http.NewRequest(http.MethodPost, e.api+"/follow/decline", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("declineFollow status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) unfollowUser(t *testing.T, token, targetID string) (int, error) {
	t.Helper()

	bodyBytes, _ := json.Marshal(map[string]string{"targetId": targetID})
	req, _ := http.NewRequest(http.MethodPost, e.api+"/follow/unfollow", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("unfollowUser status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) getFollowers(t *testing.T, token, userID string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, e.api+"/follow/followers?userId="+userID, nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getFollowers status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}

func (e *auditTestEnv) getFollowing(t *testing.T, token, userID string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, e.api+"/follow/following?userId="+userID, nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getFollowing status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}

func (e *auditTestEnv) getPendingFollowRequests(t *testing.T, token string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, e.api+"/follow/requests", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getPendingFollowRequests status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}

func (e *auditTestEnv) createTopic(t *testing.T, token, title, content, privacy string, allowedUserIDs []string, imgData []byte, imgName string) (int, int, error) {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("title", title)
	_ = w.WriteField("content", content)
	_ = w.WriteField("privacy", privacy)

	if len(allowedUserIDs) > 0 {
		allowedBytes, _ := json.Marshal(allowedUserIDs)
		_ = w.WriteField("allowedUserIds", string(allowedBytes))
	}

	if len(imgData) > 0 && imgName != "" {
		part, err := w.CreateFormFile("image", imgName)
		if err != nil {
			return 0, 0, err
		}
		if _, err := part.Write(imgData); err != nil {
			return 0, 0, err
		}
	}

	if err := w.Close(); err != nil {
		return 0, 0, err
	}

	req, _ := http.NewRequest(http.MethodPost, e.api+"/topics/create", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return 0, resp.StatusCode, fmt.Errorf("createTopic status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			ID any `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return 0, resp.StatusCode, err
	}

	var topicID int
	switch v := result.Data.ID.(type) {
	case float64:
		topicID = int(v)
	case string:
		topicID, _ = strconv.Atoi(v)
	}

	return topicID, resp.StatusCode, nil
}

func (e *auditTestEnv) getFeed(t *testing.T, token string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, e.api+"/topics/feed", nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getFeed status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}

	switch v := result.Data.(type) {
	case []any:
		var list []map[string]any
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				list = append(list, m)
			}
		}
		return list, resp.StatusCode, nil
	case map[string]any:
		if items, ok := v["data"].([]any); ok {
			var list []map[string]any
			for _, item := range items {
				if m, ok := item.(map[string]any); ok {
					list = append(list, m)
				}
			}
			return list, resp.StatusCode, nil
		}
	}
	return nil, resp.StatusCode, nil
}

func (e *auditTestEnv) getTopic(t *testing.T, token string, topicID int) (map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/topics/get?id=%d", e.api, topicID), nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getTopic status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}

func (e *auditTestEnv) getUserTopics(t *testing.T, token, userID string) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/topics/user?userId=%s", e.api, userID), nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getUserTopics status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}

func (e *auditTestEnv) voteTopic(t *testing.T, token string, topicID, direction int) (int, error) {
	t.Helper()

	payload := map[string]any{
		"reactionType": direction,
	}
	bodyBytes, _ := json.Marshal(payload)

	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/topics/vote?id=%d", e.api, topicID), bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, fmt.Errorf("voteTopic status %d: %s", resp.StatusCode, string(body))
	}
	return resp.StatusCode, nil
}

func (e *auditTestEnv) createComment(t *testing.T, token string, topicID int, content string, imgData []byte, imgName string) (string, int, error) {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("topicId", strconv.Itoa(topicID))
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

	req, _ := http.NewRequest(http.MethodPost, e.api+"/comments/create", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})

	resp, err := e.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode, fmt.Errorf("createComment status %d: %s", resp.StatusCode, string(body))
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

func (e *auditTestEnv) getCommentsByTopic(t *testing.T, token string, topicID int) ([]map[string]any, int, error) {
	t.Helper()

	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/comments/topic?topicId=%d", e.api, topicID), nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("getCommentsByTopic status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, resp.StatusCode, err
	}
	return result.Data, resp.StatusCode, nil
}
