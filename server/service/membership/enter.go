package membership

// ServiceGroup 会员、权益和线下收款的服务组。
//
// 拆成三个服务而不是一个大服务：
//   - ProductService    商品配置的增删改查，后台用，没有并发和事务复杂度
//   - GrantService      发放（线下收款 → 会员/批次），事务 + 幂等
//   - EntitlementService 消费（占槽、扣次、释放、汇总），行锁 + FEFO
//
// 发放和消费必须分开：发放是运营动作，每次都带操作人和幂等键；
// 消费是用户动作，走行锁和优先级。两者的并发模型完全不同，
// 放一个服务里会让人误以为可以共用同一套校验。
type ServiceGroup struct {
	ProductService
	GrantService
	EntitlementService
	AdminGrantListService
	// 公司与成员（原型 11/12，R-27）
	CompanyService
}
