// Package store persists checks in a single DynamoDB table.
//
//	pk                 sk      what
//	CHECK#<id>         META    one check (masked text + result), TTL 30 days
//	CACHE#<sha256>     META    result for an identical masked text, TTL 7 days
//	STATS              META    atomic counters: total, per verdict, per category, per language, feedback
//	RL#…               RL      rate-limiter windows (package ratelimit), TTL
//
// Only MASKED text is ever stored.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/akzhol/saqbol/internal/detector"
)

type DynamoAPI interface {
	GetItem(ctx context.Context, in *dynamodb.GetItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(ctx context.Context, in *dynamodb.PutItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	UpdateItem(ctx context.Context, in *dynamodb.UpdateItemInput, opts ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
}

var ErrNotFound = errors.New("not found")

type Store struct {
	DB    DynamoAPI
	Table string
}

// Check is what the API returns and stores.
type Check struct {
	ID     string           `json:"id"`
	Cached bool             `json:"cached"`
	Result *detector.Result `json:"result"`
}

func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("060102") + "-" + hex.EncodeToString(b)
}

// CacheKey: scams are mass-sent, so many people check the same text.
// Normalizing whitespace/case makes those requests hit the cache.
func CacheKey(masked string) string {
	norm := strings.Join(strings.Fields(strings.ToLower(masked)), " ")
	h := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(h[:])
}

func s(v string) types.AttributeValue { return &types.AttributeValueMemberS{Value: v} }
func n(v int64) types.AttributeValue {
	return &types.AttributeValueMemberN{Value: strconv.FormatInt(v, 10)}
}

func key(pk string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{"pk": s(pk), "sk": s("META")}
}

func ttl(d time.Duration) types.AttributeValue { return n(time.Now().Add(d).Unix()) }

func (st *Store) put(ctx context.Context, pk string, v any, life time.Duration) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = st.DB.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(st.Table),
		Item:      map[string]types.AttributeValue{"pk": s(pk), "sk": s("META"), "data": s(string(b)), "ttl": ttl(life)},
	})
	return err
}

func (st *Store) get(ctx context.Context, pk string, v any) error {
	out, err := st.DB.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(st.Table), Key: key(pk)})
	if err != nil {
		return err
	}
	if out.Item == nil {
		return ErrNotFound
	}
	// DynamoDB deletes expired items lazily; honour TTL ourselves.
	if t, ok := out.Item["ttl"].(*types.AttributeValueMemberN); ok {
		if exp, _ := strconv.ParseInt(t.Value, 10, 64); exp > 0 && exp < time.Now().Unix() {
			return ErrNotFound
		}
	}
	d, _ := out.Item["data"].(*types.AttributeValueMemberS)
	if d == nil {
		return ErrNotFound
	}
	return json.Unmarshal([]byte(d.Value), v)
}

func (st *Store) PutCheck(ctx context.Context, c *Check) error {
	return st.put(ctx, "CHECK#"+c.ID, c, 30*24*time.Hour)
}

func (st *Store) GetCheck(ctx context.Context, id string) (*Check, error) {
	var c Check
	if err := st.get(ctx, "CHECK#"+id, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (st *Store) GetCache(ctx context.Context, hash string) (*detector.Result, error) {
	var r detector.Result
	if err := st.get(ctx, "CACHE#"+hash, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// PutCache stores only AI-backed (hybrid) results: a rules-only fallback
// should be re-checked by the AI once quota is available again.
func (st *Store) PutCache(ctx context.Context, hash string, r *detector.Result) error {
	if r.Mode != "hybrid" {
		return nil
	}
	return st.put(ctx, "CACHE#"+hash, r, 7*24*time.Hour)
}

// Count atomically increments the global statistics counters.
func (st *Store) Count(ctx context.Context, fields ...string) error {
	if len(fields) == 0 {
		return nil
	}
	names := map[string]string{}
	parts := make([]string, len(fields))
	for i, f := range fields {
		ph := "#f" + strconv.Itoa(i)
		names[ph] = f
		parts[i] = ph + " :one"
	}
	_, err := st.DB.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(st.Table),
		Key:                       key("STATS"),
		UpdateExpression:          aws.String("ADD " + strings.Join(parts, ", ")),
		ExpressionAttributeNames:  names,
		ExpressionAttributeValues: map[string]types.AttributeValue{":one": n(1)},
	})
	return err
}

// Stats returns all counters as a flat map.
func (st *Store) Stats(ctx context.Context) (map[string]int, error) {
	out, err := st.DB.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(st.Table), Key: key("STATS")})
	if err != nil {
		return nil, err
	}
	m := map[string]int{}
	for k, v := range out.Item {
		if nv, ok := v.(*types.AttributeValueMemberN); ok {
			m[k], _ = strconv.Atoi(nv.Value)
		}
	}
	return m, nil
}

// StatFields lists the counters bumped for one result.
func StatFields(r *detector.Result, cached bool) []string {
	f := []string{"total", "verdict_" + r.Verdict, "category_" + r.Category, "lang_" + r.Language, "mode_" + r.Mode}
	if cached {
		f = append(f, "cache_hits")
	}
	return f
}

// ---- phone numbers --------------------------------------------------------
//
//	PHONE#<hmac>             META   reports counter for one number, TTL 1 year (extended on each report)
//	PHRPT#<hmac>#<reporter>  META   "this person already reported this number", TTL 30 days
//
// Both keys are keyed hashes (package phone): no phone number or IP address
// is stored.

// PhoneReports returns how many people reported the number.
func (st *Store) PhoneReports(ctx context.Context, numberHash string) (int, error) {
	out, err := st.DB.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(st.Table), Key: key("PHONE#" + numberHash)})
	if err != nil {
		return 0, err
	}
	if out.Item == nil {
		return 0, nil
	}
	if t, ok := out.Item["ttl"].(*types.AttributeValueMemberN); ok {
		if exp, _ := strconv.ParseInt(t.Value, 10, 64); exp > 0 && exp < time.Now().Unix() {
			return 0, nil
		}
	}
	nv, _ := out.Item["reports"].(*types.AttributeValueMemberN)
	if nv == nil {
		return 0, nil
	}
	c, _ := strconv.Atoi(nv.Value)
	return c, nil
}

// AddPhoneReport counts one report per reporter per number (per 30 days).
// added is false when this reporter already reported the number.
func (st *Store) AddPhoneReport(ctx context.Context, numberHash, reporterHash string) (added bool, total int, err error) {
	_, err = st.DB.PutItem(ctx, &dynamodb.PutItemInput{
		TableName:           aws.String(st.Table),
		Item:                map[string]types.AttributeValue{"pk": s("PHRPT#" + numberHash + "#" + reporterHash), "sk": s("META"), "ttl": ttl(30 * 24 * time.Hour)},
		ConditionExpression: aws.String("attribute_not_exists(pk)"),
	})
	var ccf *types.ConditionalCheckFailedException
	if errors.As(err, &ccf) {
		total, err = st.PhoneReports(ctx, numberHash)
		return false, total, err
	}
	if err != nil {
		return false, 0, err
	}
	out, err := st.DB.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                aws.String(st.Table),
		Key:                      key("PHONE#" + numberHash),
		UpdateExpression:         aws.String("ADD #r :one SET #ttl = :ttl"),
		ExpressionAttributeNames: map[string]string{"#r": "reports", "#ttl": "ttl"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":one": n(1), ":ttl": ttl(365 * 24 * time.Hour),
		},
		ReturnValues: types.ReturnValueUpdatedNew,
	})
	if err != nil {
		return false, 0, err
	}
	if nv, ok := out.Attributes["reports"].(*types.AttributeValueMemberN); ok {
		total, _ = strconv.Atoi(nv.Value)
	}
	return true, total, nil
}
