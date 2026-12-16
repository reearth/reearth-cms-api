package cms_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/jarcoal/httpmock"
	cms "github.com/reearth/reearth-cms-api/go"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

func TestCMS_UpdateItemWithVersion(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	ctx := context.Background()
	const host = "http://cms.example.com"
	const v1 = "3f6f0a4e-6f0b-4a0e-9a53-0a4c1a1d7f01"
	const v2 = "8f14e45f-ceea-467f-a0e6-6b5c1f4f6d02"

	fields := []*cms.Field{{ID: "f", Type: "text", Value: "t"}}
	metadataFields := []*cms.Field{{Key: "m", Type: "bool", Value: true}}
	// the body sent before versions were supported
	const bodyWithoutVersion = `{"fields":[{"id":"f","type":"text","value":"t"}],"metadataFields":[{"key":"m","type":"bool","value":true}]}`
	const bodyWithVersion = `{"fields":[{"id":"f","type":"text","value":"t"}],"metadataFields":[{"key":"m","type":"bool","value":true}],"version":"` + v1 + `"}`

	var bodies []string
	responder := func(status int, res any) httpmock.Responder {
		return func(req *http.Request) (*http.Response, error) {
			b, err := io.ReadAll(req.Body)
			if err != nil {
				return nil, err
			}
			bodies = append(bodies, string(b))
			return httpmock.NewJsonResponse(status, res)
		}
	}
	updated := map[string]any{"id": "a", "modelId": "mmm", "version": v2}

	t.Run("UpdateItem sends the same body as before", func(t *testing.T) {
		bodies = nil
		httpmock.Reset()
		httpmock.RegisterResponder("PATCH", host+"/api/items/a", responder(http.StatusOK, updated))
		c := lo.Must(cms.New(host, "TOKEN"))

		item, err := c.UpdateItem(ctx, "a", fields, metadataFields)
		assert.NoError(t, err)
		assert.Equal(t, &cms.Item{ID: "a", ModelID: "mmm", Version: v2}, item)

		item, err = c.UpdateItemByModel(ctx, "mmm", "a", fields, metadataFields)
		assert.NoError(t, err)
		assert.Equal(t, v2, item.Version)

		_, err = c.UpdateItem(ctx, "a", nil, nil)
		assert.NoError(t, err)

		assert.Equal(t, []string{
			bodyWithoutVersion,
			bodyWithoutVersion,
			`{"fields":null,"metadataFields":null}`,
		}, bodies)
	})

	t.Run("an empty version behaves like UpdateItem", func(t *testing.T) {
		bodies = nil
		httpmock.Reset()
		httpmock.RegisterResponder("PATCH", host+"/api/items/a", responder(http.StatusOK, updated))
		c := lo.Must(cms.New(host, "TOKEN"))

		item, err := c.UpdateItemWithVersion(ctx, "a", fields, metadataFields, "")
		assert.NoError(t, err)
		assert.Equal(t, &cms.Item{ID: "a", ModelID: "mmm", Version: v2}, item)
		assert.Equal(t, []string{bodyWithoutVersion}, bodies)
	})

	t.Run("a version is sent in the body", func(t *testing.T) {
		bodies = nil
		httpmock.Reset()
		httpmock.RegisterResponder("PATCH", host+"/api/items/a", responder(http.StatusOK, updated))
		c := lo.Must(cms.New(host, "TOKEN"))

		item, err := c.UpdateItemWithVersion(ctx, "a", fields, metadataFields, v1)
		assert.NoError(t, err)
		assert.Equal(t, &cms.Item{ID: "a", ModelID: "mmm", Version: v2}, item)
		assert.Equal(t, []string{bodyWithVersion}, bodies)
	})

	t.Run("a version is sent with a workspace", func(t *testing.T) {
		bodies = nil
		httpmock.Reset()
		httpmock.RegisterResponder("PATCH", host+"/api/ws/projects/ppp/models/mmm/items/a", responder(http.StatusOK, updated))
		c := lo.Must(cms.New(host, "TOKEN")).WithWorkspace("ws").WithProject("ppp")

		item, err := c.UpdateItemByModelWithVersion(ctx, "mmm", "a", fields, metadataFields, v1)
		assert.NoError(t, err)
		assert.Equal(t, v2, item.Version)
		assert.Equal(t, []string{bodyWithVersion}, bodies)

		_, err = c.UpdateItemWithVersion(ctx, "a", fields, metadataFields, v1)
		assert.ErrorIs(t, err, cms.ErrModelRequired)
		assert.Len(t, bodies, 1)
	})

	t.Run("409 is ErrConflict", func(t *testing.T) {
		bodies = nil
		httpmock.Reset()
		httpmock.RegisterResponder("PATCH", host+"/api/items/a", responder(http.StatusConflict, map[string]any{"error": "conflict"}))
		c := lo.Must(cms.New(host, "TOKEN"))

		item, err := c.UpdateItemWithVersion(ctx, "a", fields, metadataFields, v1)
		assert.Nil(t, item)
		assert.ErrorIs(t, err, cms.ErrConflict)
		assert.NotErrorIs(t, err, cms.ErrNotFound)
		// the text has the same form as for any other status
		assert.EqualError(t, err, `failed to update an item: failed to request: code=409, body={"error":"conflict"}`)
		assert.Equal(t, []string{bodyWithVersion}, bodies)
	})

	t.Run("other errors are unchanged", func(t *testing.T) {
		httpmock.Reset()
		c := lo.Must(cms.New(host, "TOKEN"))

		httpmock.RegisterResponder("PATCH", host+"/api/items/a", responder(http.StatusBadRequest, "bad"))
		_, err := c.UpdateItemWithVersion(ctx, "a", fields, metadataFields, v1)
		assert.EqualError(t, err, `failed to update an item: failed to request: code=400, body="bad"`)
		assert.NotErrorIs(t, err, cms.ErrConflict)

		httpmock.RegisterResponder("PATCH", host+"/api/items/a", responder(http.StatusNotFound, "not found"))
		_, err = c.UpdateItemWithVersion(ctx, "a", fields, metadataFields, v1)
		assert.EqualError(t, err, "failed to update an item: not found")
		assert.ErrorIs(t, err, cms.ErrNotFound)
		assert.NotErrorIs(t, err, cms.ErrConflict)
	})
}

func TestCMS_ItemVersion(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	ctx := context.Background()
	const host = "http://cms.example.com"

	httpmock.RegisterResponder("GET", host+"/api/items/a", httpmock.NewJsonResponderOrPanic(http.StatusOK, map[string]any{
		"id":      "a",
		"version": "v1",
		"parents": []string{"v0"},
		"refs":    []string{"latest"},
		"referencedItems": []map[string]any{
			{"id": "b", "version": "v2"},
		},
	}))
	httpmock.RegisterResponder("GET", host+"/api/models/mmm/items", httpmock.NewJsonResponderOrPanic(http.StatusOK, map[string]any{
		"items": []map[string]any{
			{"id": "a", "version": "v1"},
			{"id": "c"},
		},
		"page":       1,
		"perPage":    50,
		"totalCount": 2,
	}))
	httpmock.RegisterResponder("POST", host+"/api/models/mmm/items", httpmock.NewJsonResponderOrPanic(http.StatusOK, map[string]any{
		"id":      "a",
		"version": "v1",
	}))

	c := lo.Must(cms.New(host, "TOKEN"))

	item, err := c.GetItem(ctx, "a", false)
	assert.NoError(t, err)
	assert.Equal(t, &cms.Item{
		ID:              "a",
		Version:         "v1",
		ReferencedItems: []*cms.Item{{ID: "b", Version: "v2"}},
	}, item)

	items, err := c.GetItems(ctx, "mmm", false)
	assert.NoError(t, err)
	assert.Equal(t, []cms.Item{{ID: "a", Version: "v1"}, {ID: "c"}}, items.Items)

	item, err = c.CreateItem(ctx, "mmm", nil, nil)
	assert.NoError(t, err)
	assert.Equal(t, "v1", item.Version)
}

func TestItem_VersionJSON(t *testing.T) {
	// an item without a version is marshaled as before
	b, err := json.Marshal(cms.Item{ID: "a", ModelID: "m"})
	assert.NoError(t, err)
	assert.Equal(t, `{"id":"a","modelId":"m","fields":null,"createdAt":"0001-01-01T00:00:00Z","updatedAt":"0001-01-01T00:00:00Z"}`, string(b))

	b, err = json.Marshal(cms.Item{ID: "a", ModelID: "m", Version: "v1"})
	assert.NoError(t, err)
	assert.Equal(t, `{"id":"a","modelId":"m","fields":null,"createdAt":"0001-01-01T00:00:00Z","updatedAt":"0001-01-01T00:00:00Z","version":"v1"}`, string(b))
}

func TestItem_CloneVersion(t *testing.T) {
	assert.Equal(t, &cms.Item{ID: "a", ModelID: "m", Version: "v1"}, (&cms.Item{ID: "a", ModelID: "m", Version: "v1"}).Clone())
	assert.Equal(t, &cms.Item{ID: "a", ModelID: "m"}, (&cms.Item{ID: "a", ModelID: "m"}).Clone())
}
