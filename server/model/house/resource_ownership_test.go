package house

import "testing"

// 这两种来源的字段组合是归属判断的全部输入，用表驱动把它们钉住。
// 以后如果有人改了 SourceType 的取值或 Owner 的语义，这里会先红。
func TestResourceOwnership(t *testing.T) {
	const agentID, landlordID, otherID = uint(11), uint(22), uint(33)

	cases := []struct {
		name         string
		resource     Resource
		wantKind     OwnerKind
		wantOwnerID  uint
		canEditByIDs []uint // 能编辑的用户
		cannotEdit   []uint // 不能编辑的用户
	}{
		{
			name:         "经纪人房源",
			resource:     Resource{SourceType: ResourceSourceAgent, Owner: agentID},
			wantKind:     OwnerKindAgent,
			wantOwnerID:  agentID,
			canEditByIDs: []uint{agentID},
			cannotEdit:   []uint{landlordID, otherID, 0},
		},
		{
			// 存量数据在回填完成前 source_type 是空串，必须仍按经纪人房源处理。
			name:         "存量房源，source_type 为空",
			resource:     Resource{SourceType: "", Owner: agentID},
			wantKind:     OwnerKindAgent,
			wantOwnerID:  agentID,
			canEditByIDs: []uint{agentID},
			cannotEdit:   []uint{otherID, 0},
		},
		{
			// 房东直租房源，含房东自己发的和经纪人邀约授权来的——两者共用
			// landlord_direct 一个取值，在房源表上没有区别。
			//
			// cannotEdit 里的 agentID 是关键：邀约房源归房东，发起邀约的经纪人
			// 既没有归属关系也不能编辑。
			name:         "房东直租房源",
			resource:     Resource{SourceType: ResourceSourceLandlordDirect, LandlordUserID: landlordID},
			wantKind:     OwnerKindLandlord,
			wantOwnerID:  landlordID,
			canEditByIDs: []uint{landlordID},
			cannotEdit:   []uint{agentID, otherID, 0},
		},
		{
			// 脏数据：房东直租房源被误写了 owner。归属判断只看 source_type，
			// 所以这个 owner 不该让经纪人拿到任何权限。
			name: "房东直租房源被误写 owner",
			resource: Resource{
				SourceType:     ResourceSourceLandlordDirect,
				Owner:          agentID,
				LandlordUserID: landlordID,
			},
			wantKind:     OwnerKindLandlord,
			wantOwnerID:  landlordID,
			canEditByIDs: []uint{landlordID},
			cannotEdit:   []uint{agentID, otherID},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.resource.OwnerKind(); got != c.wantKind {
				t.Errorf("OwnerKind() = %v, 期望 %v", got, c.wantKind)
			}
			if got := c.resource.OwnerUserID(); got != c.wantOwnerID {
				t.Errorf("OwnerUserID() = %d, 期望 %d", got, c.wantOwnerID)
			}
			for _, id := range c.canEditByIDs {
				if !c.resource.CanEditBy(id) {
					t.Errorf("CanEditBy(%d) = false, 期望 true", id)
				}
			}
			for _, id := range c.cannotEdit {
				if c.resource.CanEditBy(id) {
					t.Errorf("CanEditBy(%d) = true, 期望 false", id)
				}
			}
		})
	}
}

// 批量接口的归属过滤。这里每一条都对应一种真实的越权传参方式，
// 漏掉任何一条都意味着能操作别人的房源。
func TestRejectUnauthorizedIDs(t *testing.T) {
	const agentID, landlordID, otherID = uint(11), uint(22), uint(33)

	// 库里的数据：1、2 归 agentID，3 归别的经纪人，4 是房东直租房源。
	found := []Resource{
		{ID: 1, SourceType: ResourceSourceAgent, Owner: agentID},
		{ID: 2, SourceType: "", Owner: agentID},
		{ID: 3, SourceType: ResourceSourceAgent, Owner: otherID},
		{ID: 4, SourceType: ResourceSourceLandlordDirect, LandlordUserID: landlordID},
	}

	cases := []struct {
		name         string
		requested    []uint
		userID       uint
		wantRejected []uint
	}{
		{
			name:         "全是自己的房源",
			requested:    []uint{1, 2},
			userID:       agentID,
			wantRejected: nil,
		},
		{
			name:         "夹带了别人的房源",
			requested:    []uint{1, 3},
			userID:       agentID,
			wantRejected: []uint{3},
		},
		{
			// 房东直租房源不归任何经纪人，邀约人也一样。
			name:         "夹带了房东直租房源",
			requested:    []uint{1, 4},
			userID:       agentID,
			wantRejected: []uint{4},
		},
		{
			// 查不到的 ID 算无权操作，不能当成「不存在」放过去。
			name:         "传了库里没有的 ID",
			requested:    []uint{1, 999},
			userID:       agentID,
			wantRejected: []uint{999},
		},
		{
			name:         "房东操作自己的房源",
			requested:    []uint{4},
			userID:       landlordID,
			wantRejected: nil,
		},
		{
			name:         "房东夹带经纪人房源",
			requested:    []uint{4, 1},
			userID:       landlordID,
			wantRejected: []uint{1},
		},
		{
			// 未登录时 userID 为 0，必须全部拒绝。
			name:         "userID 为 0",
			requested:    []uint{1, 2, 4},
			userID:       0,
			wantRejected: []uint{1, 2, 4},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RejectUnauthorizedIDs(found, c.requested, c.userID)
			if len(got) != len(c.wantRejected) {
				t.Fatalf("RejectUnauthorizedIDs() = %v, 期望 %v", got, c.wantRejected)
			}
			for i := range got {
				if got[i] != c.wantRejected[i] {
					t.Errorf("RejectUnauthorizedIDs() = %v, 期望 %v", got, c.wantRejected)
					return
				}
			}
		})
	}
}

// 0 值用户 ID 不能匹配上任何房源，否则未登录请求可能拿到权限。
func TestResourceOwnershipRejectsZeroUserID(t *testing.T) {
	agentRes := Resource{SourceType: ResourceSourceAgent, Owner: 0}
	if agentRes.BelongsToAgent(0) {
		t.Error("BelongsToAgent(0) 在 Owner=0 时应为 false")
	}

	landlordRes := Resource{SourceType: ResourceSourceLandlordDirect, LandlordUserID: 0}
	if landlordRes.BelongsToLandlord(0) {
		t.Error("BelongsToLandlord(0) 在 LandlordUserID=0 时应为 false")
	}
}
