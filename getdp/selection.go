// SPDX-License-Identifier: GPL-2.0-only

package getdp

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/wire"
)

// faceRefPrefix and bodyRefPrefix match the host's SelectionResult reference grammar:
// "<kind>/" + URL-safe base64 of the raw topology or body reference key.
const (
	faceRefPrefix = "face/"
	bodyRefPrefix = "body/"
)

// decodeSelectedFaces keeps only face references in a selection and decodes each into
// the raw reference key face.calculateFacets resolves.
func decodeSelectedFaces(refs []string) []string {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		if key, ok := decodeFaceRef(ref); ok {
			out = append(out, key)
		}
	}
	return out
}

// encodeFaceRef renders a raw face key back into the host's selection encoding.
func encodeFaceRef(rawKey string) string {
	return faceRefPrefix + base64.RawURLEncoding.EncodeToString([]byte(rawKey))
}

// decodeFaceRef turns a "face/<url-base64>" selection reference into its raw key.
func decodeFaceRef(ref string) (string, bool) {
	return decodePrefixedRef(ref, faceRefPrefix)
}

// encodeBodyRef renders a body reference key into the host's "body/<url-base64>" encoding.
func encodeBodyRef(rawKey string) string {
	return bodyRefPrefix + base64.RawURLEncoding.EncodeToString([]byte(rawKey))
}

// decodeBodyRef turns a "body/<url-base64>" selection reference into its raw key.
func decodeBodyRef(ref string) (string, bool) {
	return decodePrefixedRef(ref, bodyRefPrefix)
}

// decodePrefixedRef strips prefix and base64url-decodes the remainder.
func decodePrefixedRef(ref, prefix string) (string, bool) {
	if !strings.HasPrefix(ref, prefix) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(ref, prefix))
	if err != nil {
		return "", false
	}
	return string(raw), true
}

// decodeSelectedBodies maps picked "body/<url-base64>" references onto solid body indexes.
// Empty refs return nil ("all unclaimed bodies").
func decodeSelectedBodies(refs []string, solids []wire.BodyInfo) []int {
	var indices []int
	for _, ref := range refs {
		key, ok := decodeBodyRef(ref)
		if !ok {
			continue
		}
		if idx, found := resolveBodyIndex(key, solids); found {
			indices = append(indices, idx)
		}
	}
	return indices
}

// resolveBodyIndex matches a decoded body key against solids or synthetic "body<N>" keys.
func resolveBodyIndex(key string, solids []wire.BodyInfo) (int, bool) {
	for _, b := range solids {
		if b.Key == key {
			return b.Index, true
		}
	}
	if num, ok := strings.CutPrefix(key, "body"); ok {
		if idx, err := strconv.Atoi(num); err == nil && idx >= 0 {
			return idx, true
		}
	}
	return 0, false
}

// bodyRows renders body indexes into PanelReferenceRow entries for a PanelReferenceList.
func bodyRows(indices []int, solids []wire.BodyInfo) []wire.PanelReferenceRow {
	rows := make([]wire.PanelReferenceRow, 0, len(indices))
	for _, idx := range indices {
		key, label := bodyKeyAndLabel(idx, solids)
		rows = append(rows, wire.PanelReferenceRow{Ref: encodeBodyRef(key), Label: label})
	}
	return rows
}

// bodyKeyAndLabel finds a body's reference key and display label from solids, with a deterministic fallback.
func bodyKeyAndLabel(index int, solids []wire.BodyInfo) (string, string) {
	for _, b := range solids {
		if b.Index == index && b.Key != "" {
			name := b.Name
			if name == "" {
				name = fmt.Sprintf("Body %d", index+1)
			}
			return b.Key, name
		}
	}
	return fmt.Sprintf("body%d", index), fmt.Sprintf("Body %d", index+1)
}
