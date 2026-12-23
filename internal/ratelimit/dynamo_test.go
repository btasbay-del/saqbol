package ratelimit

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/akzhol/saqbol/internal/llm"
)

// memDB emulates the conditional ADD used by the limiter.
type memDB struct {
	mu sync.Mutex
	c  map[string]int
}

func (m *memDB) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := in.Key["pk"].(*types.AttributeValueMemberS).Value
	limit, _ := strconv.Atoi(in.ExpressionAttributeValues[":limit"].(*types.AttributeValueMemberN).Value)
	if m.c[key] >= limit {
		return nil, &types.ConditionalCheckFailedException{}
	}
	m.c[key]++
	return &dynamodb.UpdateItemOutput{}, nil
}

func TestDailyQuota(t *testing.T) {
	db := &memDB{c: map[string]int{}}
	d := NewDynamo(db, "t", Limits{PerMinute: 1000, PerDay: 3})
	for i := 0; i < 3; i++ {
		if err := d.Acquire(context.Background(), "generate"); err != nil {
			t.Fatalf("acquire %d: %v", i, err)
		}
	}
	if err := d.Acquire(context.Background(), "generate"); !errors.Is(err, llm.ErrDailyQuota) {
		t.Fatalf("want daily quota, got %v", err)
	}
}

func TestMinuteWindowBlocksUntilContextEnds(t *testing.T) {
	db := &memDB{c: map[string]int{}}
	d := NewDynamo(db, "t", Limits{PerMinute: 1})
	fixed := time.Date(2026, 11, 22, 10, 30, 15, 0, time.UTC)
	d.Now = func() time.Time { return fixed } // no minute rollover during the test
	if err := d.Acquire(context.Background(), "generate"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := d.Acquire(ctx, "generate"); !errors.Is(err, llm.ErrRateLimited) {
		t.Fatalf("want rate limited, got %v", err)
	}
}

func TestSecondsUntilReset(t *testing.T) {
	d := NewDynamo(&memDB{}, "t", Limits{})
	s := d.SecondsUntilDailyReset()
	if s <= 0 || s > 25*3600 {
		t.Fatalf("bad reset seconds %d", s)
	}
}
