package search

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/house"
)

func TestPromotionSortKeyPrioritizesPromotionThenRefresh(t *testing.T) {
	now := time.Now()
	earlier := now.Add(-time.Hour)
	promotedOld := FromDeviceDB(&house.Resource{ID: 1, IsPromoted: true, UpdatedLastAt: earlier})
	regularNew := FromDeviceDB(&house.Resource{ID: 2, UpdatedLastAt: now})
	promotedNew := FromDeviceDB(&house.Resource{ID: 3, IsPromoted: true, UpdatedLastAt: now})
	if !(promotedNew.PromotionSort > promotedOld.PromotionSort && promotedOld.PromotionSort > regularNew.PromotionSort) {
		t.Fatalf("incorrect promotion order: %q %q %q", promotedNew.PromotionSort, promotedOld.PromotionSort, regularNew.PromotionSort)
	}
	if got := promotedNew.ToData()["promotion_sort"]; got != promotedNew.PromotionSort {
		t.Fatalf("sort key missing from index: %v", got)
	}
}

func TestIndexUsesExistingLongRentalFields(t *testing.T) {
	resource := &house.Resource{Price: 1500, CommissionPrice: 200, ShortPrice: 1800, ShortCommission: 100}
	data := FromDeviceDB(resource).ToData()
	for key, want := range map[string]int{"price": 1500, "commission_price": 200, "short_price": 1800, "short_commission": 100} {
		if data[key] != want {
			t.Fatalf("%s = %v, want %d", key, data[key], want)
		}
	}
	for _, key := range []string{"long_price", "long_commission"} {
		if _, exists := data[key]; exists {
			t.Fatalf("unexpected duplicate long rental field %s", key)
		}
	}
}
