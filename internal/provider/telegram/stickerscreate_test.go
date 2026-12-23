package telegram

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func createArgs(env *mediaEnv, stickerType string, extra, sticker map[string]any) map[string]any {
	s := env.inputSticker(botTarget)
	for key, value := range sticker {
		s[key] = value
	}
	args := map[string]any{"user_id": 42, "name": "masks_by_mybot", "title": "Masks",
		"sticker_type": stickerType, "stickers": []any{s}}
	for key, value := range extra {
		args[key] = value
	}
	return args
}

func TestStickerSetCreateSendsMaskPositionAndRepainting(t *testing.T) {
	mask := map[string]any{"point": "eyes", "x_shift": 0, "y_shift": -1.5, "scale": 2}
	for name, c := range map[string]struct {
		stickerType    string
		extra, sticker map[string]any
		want           string
	}{
		"mask": {"mask", nil, map[string]any{"mask_position": mask},
			`"mask_position":{"point":"eyes","x_shift":0,"y_shift":-1.5,"scale":2}`},
		"repainting": {"custom_emoji", map[string]any{"needs_repainting": true}, nil, `"needs_repainting":true`},
	} {
		env := newSetEnv(t)
		if _, err := env.stickerSet("create", createArgs(env, c.stickerType, c.extra, c.sticker)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if sent := string(env.requests[1].body); !strings.Contains(sent, c.want) {
			t.Errorf("%s: body %s lacks %s", name, sent, c.want)
		}
	}
}

func TestStickerSetCreateRefusesMaskPositionAndRepaintingBeforeSecretAndNetwork(t *testing.T) {
	mask := map[string]any{"point": "eyes", "x_shift": 0, "y_shift": 0, "scale": 1}
	for name, c := range map[string]struct {
		stickerType    string
		extra, sticker map[string]any
	}{
		"mask in regular set":  {"regular", nil, map[string]any{"mask_position": mask}},
		"incomplete mask":      {"mask", nil, map[string]any{"mask_position": map[string]any{"point": "eyes"}}},
		"repainting mask set":  {"mask", map[string]any{"needs_repainting": true}, nil},
		"repainting unset set": {"", map[string]any{"needs_repainting": true}, nil},
	} {
		env := newSetEnv(t)
		_, err := env.stickerSet("create", createArgs(env, c.stickerType, c.extra, c.sticker))
		var refused *provider.InvalidRequestError
		if !errors.As(err, &refused) || env.lookups != 0 || mutations(env) != 0 {
			t.Errorf("%s: err %v, lookups %d", name, err, env.lookups)
		}
	}
}
