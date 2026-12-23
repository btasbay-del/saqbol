package store

import (
	"context"
	"strconv"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// fakeDB is just enough DynamoDB for the phone report calls.
type fakeDB struct {
	items    map[string]bool
	counters map[string]int
}

func pk(k map[string]types.AttributeValue) string {
	return k["pk"].(*types.AttributeValueMemberS).Value
}

func (f *fakeDB) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	c, ok := f.counters[pk(in.Key)]
	if !ok {
		return &dynamodb.GetItemOutput{}, nil
	}
	return &dynamodb.GetItemOutput{Item: map[string]types.AttributeValue{"reports": n(int64(c))}}, nil
}

func (f *fakeDB) PutItem(_ context.Context, in *dynamodb.PutItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	k := pk(in.Item)
	if in.ConditionExpression != nil && f.items[k] {
		return nil, &types.ConditionalCheckFailedException{}
	}
	f.items[k] = true
	return &dynamodb.PutItemOutput{}, nil
}

func (f *fakeDB) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	k := pk(in.Key)
	f.counters[k]++
	return &dynamodb.UpdateItemOutput{Attributes: map[string]types.AttributeValue{
		"reports": &types.AttributeValueMemberN{Value: strconv.Itoa(f.counters[k])},
	}}, nil
}

func TestPhoneReportsDynamo(t *testing.T) {
	st := &Store{DB: &fakeDB{items: map[string]bool{}, counters: map[string]int{}}, Table: "t"}
	ctx := context.Background()

	if c, _ := st.PhoneReports(ctx, "num"); c != 0 {
		t.Fatalf("new number: %d", c)
	}
	if added, total, err := st.AddPhoneReport(ctx, "num", "alice"); !added || total != 1 || err != nil {
		t.Fatalf("first report: %v %d %v", added, total, err)
	}
	if added, total, err := st.AddPhoneReport(ctx, "num", "alice"); added || total != 1 || err != nil {
		t.Fatalf("repeat report must not count: %v %d %v", added, total, err)
	}
	if added, total, _ := st.AddPhoneReport(ctx, "num", "bob"); !added || total != 2 {
		t.Fatalf("second person: %v %d", added, total)
	}
	if c, _ := st.PhoneReports(ctx, "num"); c != 2 {
		t.Fatalf("stored count: %d", c)
	}
}
