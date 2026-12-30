package util

import (
	"context"
	"testing"
)

func TestActorContext(t *testing.T) {
	if ActorFrom(context.Background()) != "" {
		t.Fatal("no actor by default")
	}
	if ActorFrom(WithActor(context.Background(), "user-1")) != "user-1" {
		t.Fatal("actor must round-trip")
	}
}
