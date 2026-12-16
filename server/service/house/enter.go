package house

type ServiceGroup struct {
	ResourceService
	ResourceExpiryService
	VirtualNumberService
	LandlordInviteService
	LandlordAuthorizationService
	LandlordResourceService
	FavoriteService
	StatisService
	RewardService
	ContactQuotaService
	ShareService
	// 索引同步补偿队列（§10.1：事务提交后补偿，状态可查）
	IndexSyncService
}
