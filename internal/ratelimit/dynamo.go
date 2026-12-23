// Package ratelimit implements a distributed fixed-window limiter on DynamoDB.
//
// Why: Lambda scales out horizontally, and every instance would otherwise
// call the Gemini free tier independently. One conditional atomic counter
// per minute (RPM) and per day (RPD) — shared by all instances — keeps the
// whole fleet under the provider quota. Each Acquire costs one write unit;
// counters expire via DynamoDB TTL, so the table never grows.
package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"time"
	_ "time/tzdata" // Lambda's provided.al2023 image has no zoneinfo

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/akzhol/saqbol/internal/llm"
)

type UpdateAPI interface {
	UpdateItem(ctx context.Context, in *dynamodb.UpdateItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

type Limits struct {
	PerMinute int // provider RPM budget for this deployment (0 = unlimited)
	PerDay    int // provider RPD budget (0 = unlimited) — the free-tier guard
}

type Dynamo struct {
	DB     UpdateAPI
	Table  string
	Limits Limits
	Now    func() time.Time
	// Location used for the daily window. Gemini resets RPD at midnight
	// Pacific time, so the day key follows America/Los_Angeles.
	Loc *time.Location
}

func NewDynamo(db UpdateAPI, table string, l Limits) *Dynamo {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		loc = time.UTC
	}
	return &Dynamo{DB: db, Table: table, Limits: l, Now: time.Now, Loc: loc}
}

var errWindowFull = errors.New("window full")

// incr atomically increments counter `key` if it is below `limit`.
func (d *Dynamo) incr(ctx context.Context, key string, limit int, ttl time.Time) error {
	_, err := d.DB.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.Table),
		Key: map[string]types.AttributeValue{
			"pk": &types.AttributeValueMemberS{Value: key},
			"sk": &types.AttributeValueMemberS{Value: "RL"},
		},
		UpdateExpression:    aws.String("ADD #c :one SET #ttl = if_not_exists(#ttl, :ttl)"),
		ConditionExpression: aws.String("attribute_not_exists(#c) OR #c < :limit"),
		ExpressionAttributeNames: map[string]string{
			"#c": "c", "#ttl": "ttl",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":one":   &types.AttributeValueMemberN{Value: "1"},
			":limit": &types.AttributeValueMemberN{Value: strconv.Itoa(limit)},
			":ttl":   &types.AttributeValueMemberN{Value: strconv.FormatInt(ttl.Unix(), 10)},
		},
	})
	var ccf *types.ConditionalCheckFailedException
	if errors.As(err, &ccf) {
		return errWindowFull
	}
	return err
}

// Acquire waits for a per-minute slot (until ctx ends — the API gives it only
// a few seconds) and then takes a per-day slot. If the daily budget is spent
// it returns llm.ErrDailyQuota immediately. Either error makes the detector
// fall back to rules-only mode instead of failing the request.
func (d *Dynamo) Acquire(ctx context.Context, kind string) error {
	perMin, perDay := d.Limits.PerMinute, d.Limits.PerDay
	for perMin > 0 {
		now := d.Now().UTC()
		key := fmt.Sprintf("RL#%s#M#%s", kind, now.Format("200601021504"))
		err := d.incr(ctx, key, perMin, now.Add(10*time.Minute))
		if err == nil {
			break
		}
		if !errors.Is(err, errWindowFull) {
			return fmt.Errorf("ratelimit: %w", err)
		}
		// sleep to the next minute boundary + jitter so instances do not stampede
		wait := time.Until(now.Truncate(time.Minute).Add(time.Minute)) +
			time.Duration(rand.Int64N(int64(2*time.Second)))
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: waiting for rate-limit window: %v", llm.ErrRateLimited, ctx.Err())
		case <-time.After(wait):
		}
	}
	if perDay > 0 {
		now := d.Now().In(d.Loc)
		key := fmt.Sprintf("RL#%s#D#%s", kind, now.Format("20060102"))
		err := d.incr(ctx, key, perDay, now.Add(48*time.Hour))
		if errors.Is(err, errWindowFull) {
			return llm.ErrDailyQuota
		}
		if err != nil {
			return fmt.Errorf("ratelimit: %w", err)
		}
	}
	return nil
}

// SecondsUntilDailyReset tells the UI when the AI budget will be available again.
func (d *Dynamo) SecondsUntilDailyReset() int32 {
	now := d.Now().In(d.Loc)
	y, m, day := now.Date()
	next := time.Date(y, m, day+1, 0, 5, 0, 0, d.Loc)
	return int32(next.Sub(now).Seconds())
}
