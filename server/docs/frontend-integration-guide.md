# 找房集市本期前端接口对接文档

更新时间：2026-11-19

适用范围：经纪人小程序、房东小程序、运营管理后台。本文依据当前工作区后端路由与实现整理；状态为**开发联调稿**，不是生产接口验收通过证明。完整结构可结合 [Swagger JSON](swagger.json) 查看；文末为本期新增与变更接口索引。

本期变更以 `origin/feature-v2` 提交 `658cd58b` 为基线；已有接口的新增入参、新增出参和行为变化标在对应接口说明中。

## 1. 对接前先看

### 1.1 地址、鉴权和角色

文中路径均为相对于服务 `system.router-prefix` 的路径。示例配置该前缀为空；具体测试/生产域名、反向代理前缀由部署环境提供，不要在代码中固定 `/api`。

| 调用方 | 鉴权方式 | 说明 |
| --- | --- | --- |
| 经纪人小程序 | 请求头 `x-token: <经纪人token>` | 后端从 token 获取用户身份和归属，无需额外传 `x-user-id`。 |
| 房东小程序 | `x-token: <房东token>` | `/landlord/*` 只接受房东身份；经纪人 token 无法调用。 |
| 运营后台 | `x-token: <后台token>` | `/house/*` 挂 JWT 和 Casbin 权限，接口存在不代表所有后台角色都有权调用。 |
| 邀约授权页 | 邀约 `shareToken` | 公开读取邀约、上传授权图片和提交授权；前端不能自报 openid、手机号或房东用户 ID。 |

`/wx/login` 供经纪人和房东共用。服务端根据微信身份和手机号查找已有账号，返回 `role` 和对应身份的 token；普通登录不会自动创建账号。真实微信环境尚待联调。

部分成功响应头可能返回 `new-token`、`new-expires-at`，客户端应沿用现有刷新机制更新 token。经纪人与房东的数字 ID 属于不同用户表，前端不能用 ID 数值推断身份或互换 token。

### 1.2 统一微信登录

`POST /wx/login` 为经纪人和房东共用的公开接口，沿用现有请求参数：

```json
{"mobile":"手机号","smn":"短信验证码","code":"wx.login返回的code"}
```

请求字段：

| 字段 | 类型 | 必填 | 本期变化 | 说明 |
| --- | --- | --- | --- | --- |
| `mobile` | string | 是 | 已有 | 接收短信的手机号。 |
| `smn` | string | 是 | 已有 | 短信验证码。 |
| `code` | string | 是 | 已有，校验收紧 | `wx.login` 返回的临时凭证，当前必须非空。 |

成功响应 `data` 字段：

| 字段 | 类型 | 本期变化 | 说明 |
| --- | --- | --- | --- |
| `user` | object | 已有，结构按角色区分 | 经纪人和房东使用不同用户结构。 |
| `user.canInviteLandlord` | boolean | 新增 | 仅经纪人用户结构中有此字段，表示邀约资格。 |
| `token` | string | 已有 | 后续请求通过 `x-token` 携带。 |
| `expiresAt` | number | 已有 | token 到期毫秒时间戳。 |
| `role` | string | 新增 | `agent` 经纪人；`landlord` 房东。 |

先调用公开接口 `POST /base/sendSms`，请求 `{"mobile":"手机号"}`；发送成功后验证码有效期为 120 秒。再调用 `/wx/login`：服务端验证短信验证码并使用 `code` 换取微信 openid，然后根据手机号和微信身份查找已有账号。验证码发送成功仅表示短信发送及验证码保存成功，不代表登录成功。
成功返回 `data.user`、`data.token`、`data.expiresAt`（毫秒时间戳）和 `data.role`。`role=agent` 对应经纪人，`role=landlord` 对应房东；前端根据 `role` 进入对应页面并使用返回 token。两种角色的 `user` 结构不同，不要用用户 ID 的数值或 `user` 字段猜测角色。老经纪人响应保留原有字段，新增 `role`。

手机号或 openid 分别匹配不同账号时返回失败，不自动合并。没有账号时返回失败；普通登录不会为房东建号，房东首次建号仍走邀约授权。房东 token 失效后可用同一登录接口重新签发，无须重复授权已完成的邀约。真实微信及短信链路尚需联调。短信验证码验证成功后立即失效；即使后续微信 code 校验或账号检查失败，也需要重新获取验证码。开启多点登录控制需要 Redis，相关真实环境仍需联调。

**本期变更**：新增入参无；`code` 现在明确要求非空。新增出参 `data.role`（`agent` / `landlord`）及经纪人 `data.user.canInviteLandlord`（boolean）。`user`、`token`、`expiresAt` 是既有字段；房东与经纪人的 `user` 结构不同。

### 1.3 微信手机号授权登录

`POST /wx/getMobile` 同样兼容经纪人和房东，继续使用这个接口原有的字段：

```json
{
  "openidCode": "wx.login返回的code",
  "mobileCode": "微信手机号授权返回的code",
  "encryptedData": "微信用户资料密文",
  "iv": "微信用户资料iv"
}
```

请求字段：

| 字段 | 类型 | 本期变化 | 说明 |
| --- | --- | --- | --- |
| `openidCode` | string | 已有 | `wx.login` 临时凭证，必传。 |
| `mobileCode` | string | 已有 | 微信手机号授权凭证，必传。 |
| `encryptedData` | string | 已有 | 用户资料密文，当前用于解密。 |
| `iv` | string | 已有 | 用户资料解密所需 IV。 |

成功响应 `data` 字段：

| 字段 | 类型 | 本期变化 | 说明 |
| --- | --- | --- | --- |
| `user` | object | 已有，结构按角色区分 | 返回经纪人或房东用户。 |
| `user.canInviteLandlord` | boolean | 新增 | 仅经纪人用户结构包含。 |
| `token` | string | 已有 | 后续请求携带的 token。 |
| `expiresAt` | number | 已有 | token 到期毫秒时间戳。 |
| `role` | string | 新增 | `agent` 或 `landlord`。 |

当前实现要求 `openidCode`、`mobileCode`，并按原有流程解密 `encryptedData` 和 `iv`。如果微信 openid 已绑定账号，后端沿用原有优化，直接识别账号，不再调用微信付费手机号接口；如果没有绑定，后端使用 `mobileCode` 换取手机号，再查找已有账号。两个用户表存在身份冲突时拒绝登录；没有账号时不自动创建。

成功返回 `data.user`、`data.token`、`data.expiresAt`（毫秒时间戳）及 `data.role`（`agent` / `landlord`），前端按角色进入对应页面。字段缺失可能返回 HTTP 400，微信凭证或用户资料解密失败可能返回 HTTP 500；这两类响应可能只有 `{"error":"..."}`，没有通用的 `code`、`data`、`msg`。业务失败还需判断 `code`。真实微信流程尚需联调。`/wx/login` 保持上一节的原参数，不要求这些字段。

**本期变更**：新增入参无；原有的 `openidCode`、`mobileCode`、`encryptedData`、`iv` 保持原样。新增出参 `data.role` 和经纪人 `data.user.canInviteLandlord`；新增房东账号识别，按 `role` 区分两种 `user` 结构。

### 1.4 通用返回与错误

业务接口一般返回 HTTP 200，业务结果以 `code` 判断：

```json
{"code": 0, "data": {}, "msg": "操作成功"}
```

`code=0` 为成功；`code=7` 通常为业务失败，应展示或映射 `msg`。未登录、token 失效或身份不符可能返回 HTTP 401；后台权限失败还可能有 HTTP 403；数据库或 Redis 验证服务暂不可用时可能返回 HTTP 503，客户端应提示重试，不应当作账号已注销。不要仅凭 HTTP 200 判断成功，也不要把所有失败都判成登录过期。当前错误信息以中文 `msg` 为主，**没有稳定、完整的业务错误码枚举**，不要把文案作为长期唯一分支依据。

分页响应通常为 `data: {"list": [], "total": 0, "page": 1, "pageSize": 10}`；空列表可能为 `null`，客户端应兼容 `null` 和 `[]`。时间格式并不完全统一：Go 时间字段通常为带时区的 RFC3339 字符串，房东列表 `updatedAt` 和授权结果 `authorizedAt` 为 `YYYY-MM-DD HH:mm:ss`，登录 `expiresAt` 为毫秒时间戳，分享 `expireAtUnix` 为秒级时间戳；可空时间可能为 `null`。示例 ID、金额和时间只用于演示，不是初始化数据。

### 1.5 当前不能按已上线能力处理的事项

1. 房东直租虚拟号供应商尚未接入，关闭时获取房东电话返回失败且不扣次；不要承诺现在可以拨通。当前虚拟号开关存在两个配置来源，后台功能开关与取号逻辑可能不一致；房东直租频道本身不需要开关。
2. 阿里云实名已接入代码，但真实凭证和供应商尚未完成端到端联调；不能把模拟测试当成真实核验成功。
3. 会员中心入口开关默认关闭。`membershipEnabled=false` 时隐藏入口；已有权益仍由后端处理。
4. 邀约图片授权阶段暂按最多 9 张、空对象可清空实现；最终上限和清空规则待产品确认。房东后续编辑图片上限为 6 张。
5. 团队房源与找房超市权限的关系仍待产品确认；现有后端会按找房超市资格过滤团队房源。
6. 线上数据库、索引、微信、上传存储和实名服务都需要隔离环境联调，不能将此文档视为生产环境已部署。
7. 「出房有礼」频道本期关闭，小程序不展示该入口；存量记录由客服及既有后台流程处理。

## 2. 经纪人：实名、房源与推广

### 2.1 实名认证

`POST /center/identity/verify`，经纪人 token，JSON：

```json
{"realName":"示例姓名","idNumber":"身份证号码"}
```

成功 `data` 包含 `verified`、`status`、`realNameMasked`、`maskedIdNumber`、`verifiedAt`。身份证格式或校验位错误、供应商不一致、无记录或调用失败都不能显示为已实名。`GET /center/identity/profile` 查询已有实名档案。

经纪人发布、重新上架和发起邀约前需要实名；发起邀约还需要单独资格。房东授权发布不要求实名，房东实名认证使用 `/landlord/identity/verify`、`/landlord/identity/profile`，请求字段相同，使用房东 token。

### 2.2 普通房源录入和编辑

`POST /center/house/create`，经纪人 token，请求采用 `house.Resource` 的 JSON 字段。

**本期变更**：新增可接收入参 `short_price`、`short_commission`（业务校验和展示尚未全部完成）；新增出参 `data.resourceId`（number），旧版成功时 `data` 为空对象。`price`、`commission_price`、`remarks` 是已有字段；`remarks` 现在需要找房超市资格。来源、归属、推广、审核和时间字段由服务端设置，前端不应控制。核心示例：

```json
{
  "xiaoqu_id": 100,
  "house_type": "2居",
  "rent_type": "整租",
  "door_no": "1-2-301",
  "price": 1500,
  "commission_price": 200,
  "attachments": {"house": [{"name": "房源图片", "url": "上传后返回的地址"}]},
  "remarks": "有找房超市资格时可填"
}
```

创建请求核心字段：

| 字段 | 类型 | 必填 | 本期变化 | 说明 |
| --- | --- | --- | --- | --- |
| `xiaoqu_id` | number | 是 | 已有 | 必须是已存在的小区 ID。 |
| `house_type` | string | 接口未强制 | 已有 | 户型。 |
| `rent_type` | string | 接口未强制 | 已有 | 出租方式。 |
| `door_no` | string | 接口未强制 | 已有 | 门牌号。 |
| `price` | number | 接口未强制 | 已有 | 长租价格，元/月。 |
| `commission_price` | number | 接口未强制 | 已有 | 长租返佣，元/年。 |
| `short_price` | number | 否 | 新增 | 短租价格；业务校验和展示尚未全部完成。 |
| `short_commission` | number | 否 | 新增 | 短租返佣；业务校验和展示尚未全部完成。 |
| `attachments` | object | 否 | 已有 | 分类图片，示例见上。 |
| `remarks` | string | 否 | 已有，权限变化 | 非空时要求找房超市资格。 |

创建成功响应字段：

| 字段 | 类型 | 本期变化 | 说明 |
| --- | --- | --- | --- |
| `data.resourceId` | number | 新增 | 新建房源 ID，可用于保存私有房东电话。 |

`xiaoqu_id` 是数值小区 ID；`price` 以元/月、`commission_price` 以元/年表达。上例演示接口实际字段，并不替代前端应做的页面必填校验。后端会从登录态设置发布人、普通房源来源和默认联系人，忽略客户端伪造的归属。成功返回 `data.resourceId`，用于后续保存私有电话。发布需实名且有可用录房槽位；不能用前端显示的额度代替接口校验。

`POST /center/house/edit` 仅录入人可编辑，房源 ID 用 `ID`（请求 `id` 可被 Go JSON 解析）。请求会将价格、返佣、图片、户型、出租方式、房号、联系人等字段赋给待保存对象；**应提交完整编辑表单**，不要把它当作通用局部 PATCH。`remarks` 是例外：不传保留，传空字符串清空，提交该字段需有找房超市资格。保存后刷新详情和列表。

编辑请求字段：

| 字段 | 类型 | 本期变化 | 说明 |
| --- | --- | --- | --- |
| `ID` / `id` | number | 已有 | 本人房源 ID。 |
| `price`、`commission_price` | number | 已有 | 长租价格和返佣；零值保存有限制。 |
| `house_type`、`rent_type` | string | 已有 | 户型和出租方式。 |
| `room_code`、`phone`、`feature` | string | 已有 | 房间号、联系人电话和特色。 |
| `attachments` | object | 已有 | 图片集合。 |
| `remarks` | string | 已有，权限和提交行为变化 | 省略保留；空字符串清空；提交需找房超市资格。 |
| `short_price`、`short_commission` | number | 模型新增，当前编辑不生效 | 不应按已支持短租编辑对接。 |

编辑成功返回 `data: {}`，无新增出参。建议提交完整编辑表单；服务端零值限制见下文。

**编辑接口本期变更**：无可用的新增编辑入参；虽然模型包含 `short_price`、`short_commission`，当前 handler 不保存这两个请求字段。无新增出参，成功仍为 `data: {}`。新增本人归属校验，已有 `remarks` 现在区分不传、清空和权限。

**当前已知限制**：服务端使用 `Updates(struct)`，价格、返佣及其他零值或空字符串可能被忽略，不能保证把原返佣从非零改为 0 或清空普通字段。`short_price`、`short_commission` 虽存在于房源模型，当前这个编辑接口并未把请求中的这两项赋给原房源，不能承诺通过该接口修改它们。以上需后端修复后联调；备注的显式清空按前述规则处理。

长租价格和返佣使用既有字段 `price`、`commission_price`；短租使用新增字段 `short_price`、`short_commission`。空值、零值和实际展示规则请以后端实际返回及产品最终口径处理。

#### 房源对象的本期新增出参

以下字段相对于基线新增在 `house.Resource`，会随实际返回该对象的接口一起出现；路径可能是详情的 `data.<字段>` 或分页的 `data.list[].<字段>`，不是都位于 `data` 根部。接口仍可能按权限清空敏感内容。空时间为 `null`，金额为整数，布尔值为 `true` / `false`。

| 新增 JSON 字段 | 类型 | 含义和前端处理 |
| --- | --- | --- |
| `source_type` | string | 房源来源：`agent`、`landlord_direct`；历史记录可能为空或为 `invite_draft`。新邀约不在房源表创建草稿。 |
| `landlord_user_id` | number | 房东用户 ID；普通经纪人房源通常为 0，不能与经纪人 ID 混用。 |
| `short_price` | number | 短租价格，0 也会序列化返回。 |
| `short_commission` | number | 短租返佣，0 也会序列化返回。 |
| `published_at` | string / null | 最近一次上架时间。 |
| `expires_at` | string / null | 普通房源到期时间；房东直租和部分历史记录可能为空。 |
| `is_promoted` | boolean | 是否推广。 |
| `promoted_at` | string / null | 最近开始推广时间；取消推广后可能保留，不能仅凭其非空判断仍在推广。 |
| `off_shelf_reason` | string | 下架原因；公开详情或列表可能被清空。 |
| `rental_period` | string | 签约周期；公开详情或列表可能被清空。 |
| `off_shelf_source` | string | 下架操作来源；公开详情或列表可能被清空。 |

私有房东电话在服务端模型中是 `landlord_private_phone`，但标注为不参与 JSON 序列化，**不是上述接口的新增出参**；只通过 2.4 节的专用接口维护。已有的 `price`、`commission_price`、`remarks`、`status`、`approval_status`、`phone` 等仍是旧字段；不能把本期改变权限或含义的旧字段当作新字段。

返回位置示意：

```json
{
  "code": 0,
  "data": {
    "list": [{
      "ID": 101,
      "price": 1500,
      "commission_price": 200,
      "source_type": "agent",
      "landlord_user_id": 0,
      "short_price": 0,
      "short_commission": 0,
      "published_at": "2026-11-19T10:00:00+08:00",
      "expires_at": "2026-12-04T10:00:00+08:00",
      "is_promoted": false,
      "promoted_at": null,
      "off_shelf_reason": "",
      "rental_period": "",
      "off_shelf_source": ""
    }],
    "total": 1,
    "page": 1,
    "pageSize": 10
  },
  "msg": "获取成功"
}
```

### 2.3 我的房源、刷新、上下架与推广

| 接口 | 请求 | 使用说明 |
| --- | --- | --- |
| `POST /center/house/my` | `{"page":1,"pageSize":10}`，还可传 `orderKey`、`desc` | **新增入参：无**；**新增出参**：`data.list[]` 新增 [房源新增字段](#房源对象的本期新增出参)。`publishQuotaTotal`、`publishQuotaUsed`、`publishQuotaRemain` 是已有字段，现按有效权益计算。空列表没有条目可携带额度，可查询 `/center/membership/usage`。 |
| `POST /center/house/state` | `{"ids":[101,102],"state":1}` | **新增入参和出参：无**。**不兼容变化**：旧代码 `state=1` 下架、其他值上架；当前 `1` 上架、`2` 下架。旧客户端必须同步修改，只传 1 或 2。重新上架需实名及可用录房额度。 |
| `POST /center/house/refresh` | `{"id":101}` | 仅本人在架普通房源；成功 `data.expiresAt` 为新到期时间，不消耗额度。 |
| `POST /center/house/promote` | `{"id":101,"enabled":true}` | 当前代码要求本人、在架且审核通过；重复开启幂等，推广位不足返回失败。 |
| 同上：替换推广 | `{"id":102,"enabled":true,"replaceId":101}` | 原房源和目标房源必须属于本人，原房源须在推广；替换在事务中完成。 |
| 同上：取消推广 | `{"id":101,"enabled":false}` | 释放推广槽位；下架也会释放。 |
| `POST /center/house/del` | `{"id":101}` | **新增入参和出参：无**；增加归属校验，删除后释放占用。接口用 JSON body，执行软删除。不要按 Swagger 旧注释中的 query 传参。 |

推广接口 `POST /center/house/promote` 请求字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `id` | number | 是 | 要开启或取消推广的房源 ID。 |
| `enabled` | boolean | 是 | `true` 开启；`false` 取消。 |
| `replaceId` | number | 否 | 开启时替换的本人已推广房源 ID。 |

房源上架状态 `status`：`待出租` 为在架，`已下架` 为下架；审核 `approval_status`：空串、`通过`、`未通过`。创建普通房源时审核状态可能为空，但推广服务目前要求明确为 `通过`；不能只凭在架状态认为一定可推广。房东直租来源为 `landlord_direct`，不占经纪人录房或推广配额。

普通房源默认 15 天窗口，以实际返回 `expires_at` / 刷新返回的 `expiresAt` 为准；历史数据可能没有到期时间。权益到期后按用户有效总容量核算，超额时优先下架最近上架的房源，推广超额时优先取消最近推广；前端不要依据某一批次到期自行下架房源。刷新列表和权益数据应以服务端实际结果为准。

房源列表排序统一使用已有的 `updated_last_at`，创建、编辑、刷新、重新上架都会更新该时间；其他会更新此字段的操作也可能影响排序。不再提供单独的 `last_refresh_at`；`expires_at` 仍用于房源到期下架。数据库列表直接使用该时间，搜索列表通过索引中的 `last_update` 和 `promotion_sort` 使用该时间；部署后需重建或补同步已有房源索引，再验证两种列表排序一致。

### 2.4 找房超市私有电话

只有有找房超市资格的经纪人可维护备注和私有房东电话，只有录入人本人可读取其私有电话。普通房源 `phone` / `/center/house/mobile` 是公开给经纪人的**经纪人联系方式**，不是该私有电话。

1. 新建房源成功后取得 `data.resourceId`。
2. `POST /center/house/private-phone`，请求 `{"resourceId":101,"phone":"13800000000"}`；`phone` 传空字符串清除。
3. `GET /center/house/private-phone?id=101`，成功 `data` 包含 `phone` 和 `maskedPhone`；仅录入人且当前有资格可取到。页面可展示脱敏值，由本人使用真实号码直接拨打。不要将私有号码放入分享、埋点或其他用户页面。
4. 保存房源与保存电话是两次请求；第二步失败时保留重试入口，不能提示整套信息已全部保存。

找房超市备注可以由有权限经纪人查看；无资格用户不应显示该区块。电话和备注服务端权限仍为最终依据。

### 2.5 找房、分享与联系方式

| 接口 | 主要参数 | 说明 |
| --- | --- | --- |
| `GET /center/house/view?id=101` | query `id` | **新增入参：无**；**新增出参**：`data` 中新增 [房源新增字段](#房源对象的本期新增出参)；`follow`、`latitude`、`longitude` 是已有字段。已下架、驳回或无权查看的房源拒绝，隐私字段按服务端规则过滤。 |
| `POST /center/house/xiaoquAgg` | `xiaoquIds`、`houseType`、`rentType`、`price`、`feature`、`houseSource` | **新增入参和出参：无**；上述参数均已存在。返回小区聚合数组；`houseSource` 可传 `commission`、`landlord`、`team`，多项用逗号分隔。 |
| `POST /center/house/xiaoquPromotionAgg` | 与 `xiaoquAgg` 相同 | **新增接口**；只统计推广/急租房源，小区聚合结果中的 `num` 表示急租数量。 |
| `POST /center/house/xiaoquAggList` | 与上面相同，另含 `page`、`pageSize` | **新增入参：无**；**新增出参**：`data.list[]` 新增 [房源新增字段](#房源对象的本期新增出参)。增加隐私过滤并按推广排序；响应页码的已知差异见下文。 |
| `POST /center/house/listByXiaoqu` | `{"xiaoquId":100,"page":1,"pageSize":10}` | **新增入参：无**；**新增出参**：`data.list[]` 新增 [房源新增字段](#房源对象的本期新增出参)。可传已有 `orderKey`、`desc`；当前实际优先按推广和更新时间排序，并进行隐私过滤。 |
| `POST /center/house/landlordDirect/list` | `{"page":1,"pageSize":10}` | **本期新增接口**；仅返回 `source_type=landlord_direct`、在架且审核通过的房源。`data.list[]` 为频道卡片字段；`data.contactViewQuota` 返回当前经纪人的直租联系方式查看余额。 |
| `POST /center/house/share/map` | 搜索条件加 `token` | **新增入参：无**；**新增出参**：`data.userInfo.canInviteLandlord`（boolean），地图点位字段无新增。分享人电话等信息做清理。 |
| `POST /center/house/share/list` | 分享条件加 `token`、`xiaoquId`、分页 | **新增入参：无**；**新增出参**：`data.list[]` 新增 [房源新增字段](#房源对象的本期新增出参)。公开列表执行隐私过滤；团队房源分享规则待确认。 |
| `GET /center/house/mobile?id=101` | 经纪人 token | **新增入参和出参：无**；`mobile`、`contactViewQuotaTotal` 原来已有。房东直租现在先检查虚拟号再扣次，成功返回脱敏号码；普通房源返回经纪人联系方式。 |
| `POST /center/favorite/list` | `{"page":1,"pageSize":10}` | **新增入参：无**；**新增出参**：`data.list[]` 新增 [房源新增字段](#房源对象的本期新增出参)。 |

地图页面需要分别调用两个小区聚合接口，再按 `id` 合并：

1. `POST /center/house/xiaoquAgg`：使用地图当前筛选条件，返回小区总房源数量，结果中的 `num` 是总数。
2. `POST /center/house/xiaoquPromotionAgg`：使用完全相同的筛选条件，返回小区推广/急租数量，结果中的 `num` 是急租数。
3. 前端按小区 `id` 合并两份结果。例如第一接口返回 `{id:100,name:"紫林湾",num:3}`，第二接口返回 `{id:100,name:"紫林湾",num:2}`，页面显示“紫林湾｜3套，含2套急租”。第二接口只统计 `is_promoted = true` 的房源，两个接口都走 ZincSearch。
4. 用户点击小区后调用 `POST /center/house/xiaoquAggList` 获取房源列表。列表中的 `is_promoted` 用于显示“急租”，`feature` 拆分后显示“包物业、近地铁、可做饭”等标签，`commission_price > 0` 显示返佣，`source_type = landlord_direct` 或房源类型为房东房源时显示“直租”。

地图查询的 `xiaoquIds` 是整数数组；`price` 是价格选项编号，省略或 0 表示不限，1～7 对应 `/center/options` 的价格选项，**不是租金金额**。当前服务对超范围正数没有安全校验，前端应只传 0～7；该后端问题仍待修复。`feature` 多项以逗号分隔；`houseSource` 多项当前按条件同时叠加，不应当成“满足任一来源”。`xiaoquAggList` 请求页码按 1 起，但当前响应 `data.page` 是减 1 后的值；搜索异常也可能被返回为空列表，均需后端修复，联调时应关注。

详情 `/center/house/view` 注册为公开路由；当前会尝试解析请求中的 token 来决定经纪人可见字段，但这条公开路由不经过常规 JWT 中间件的黑名单、账号状态和多点会话校验。不得将其作为 token 有效性的验证接口；团队房源和私有字段的权限口径仍需后端安全复验。

创建分享使用经纪人 token 调用 `POST /center/house/share`，可传 `{"expireDays":7}`；不传或非正数默认 7 天。成功返回 `data.token` 和秒级 `data.expireAtUnix`，后续分享地图和列表请求体中的 `token` 传此值。分享 token 与房东邀约 `shareToken` 是两套凭证，不能互换。

房东直租取号成功时 `data` 包含 `mobile`（脱敏号码）及 `contactViewQuotaTotal`（剩余额度）；同一经纪人对同一房源 24 小时内重复查看不重复扣次。虚拟号关闭时取号失败且不扣次。`POST /center/house/call/token` 请求 `{"id":101}`，成功返回 `callToken`、`expiresAt`；再调用 `POST /center/house/call`，请求 `{"callToken":"..."}`。当前真实虚拟号服务不可用，以上为后续联调链路，不能把脱敏号码当作可直接拨通的真实号码。

房东直租频道请求 `POST /center/house/landlordDirect/list`，分页参数 `page`、`pageSize` 可省略，默认第 1 页、每页 10 条，最大 100 条。列表只包含房东发布、审核通过且在架的房源，不包含待审核、已下架或经纪人房源；不返回房东电话、精确门牌、房东用户 ID 和更新时间。响应示例：

```json
{
  "list": [{"id": 101, "xiaoqu": "紫林湾", "houseType": "2居", "rentType": "整租", "price": 1500, "feature": "包物业,近地铁", "attachments": {}, "hasPic": false}],
  "total": 1,
  "page": 1,
  "pageSize": 10,
  "contactViewQuota": {"remaining": 25, "unlimited": false}
}
```

按钮文字按 `contactViewQuota.unlimited` 和 `contactViewQuota.remaining` 显示。查看成功后，`GET /center/house/mobile?id=101` 返回的 `contactViewQuotaTotal` 是最新余额，前端用它同步更新列表按钮；同一房源 24 小时内重复查看命中去重时，余额不变。当前权益配置只有有限次数，`unlimited` 暂固定为 `false`；如产品后续需要不限次权益，需先扩展权益配置与消费校验。

### 2.6 经纪人个人资料

`GET /center/profile`、`GET /center/index` 与 `POST /center/profile` 均返回经纪人资料。**本期变更**：新增入参无；新增出参 `data.canInviteLandlord`（boolean），表示邀约资格，操作时仍由服务端校验。`POST /center/profile` 的 `wxNickName`、`headerImg`、`wxNo` 均是已有字段。

## 3. 邀约房东与房东端

### 3.1 经纪人发起邀约

`POST /center/invite/create`，经纪人 token。需实名、后台开通邀约资格、邀约开关开启，且勾选承诺。首次发起示例：

```json
{
  "xiaoquId": 100,
  "doorNo": "1-2-301",
  "houseType": "2居",
  "rentType": "整租",
  "price": 1500,
  "attachments": {"house": [{"name": "房源图", "url": "经纪人已上传图片地址"}]},
  "promiseAccepted": true
}
```

创建邀约请求字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `inviteId` | number | 重新发起时必填 | 本人之前的邀约 ID，用于复用邀约房源信息。 |
| `xiaoquId` | number | 首次发起必填 | 已存在的小区 ID。 |
| `doorNo` | string | 首次发起必填 | 房源门牌号。 |
| `houseType` | string | 首次发起必填 | 户型。 |
| `rentType` | string | 否 | 出租方式；未传默认整租。 |
| `price` | number | 首次发起必填 | 租金，必须大于 0。 |
| `attachments` | object | 否 | 邀约房源图片，总数最多 9 张。 |
| `promiseAccepted` | boolean | 是 | 必须为 `true`。 |

创建成功响应 `data` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `inviteNo` | string | 邀约编号。 |
| `inviteId` | number | 邀约 ID，可用于取消或重新发起。 |
| `shareToken` | string | 授权页使用的邀约凭证，仅创建成功时返回。 |
| `expiresAt` | string | 邀约到期时间。 |

首次发起需传 `xiaoquId`、`doorNo`、`houseType`、大于 0 的 `price` 和 `promiseAccepted=true`；图片选填、总数最多 9 张，`rentType` 未填默认为整租。重新发起时传本人原邀约的 `inviteId` 和 `promiseAccepted=true`，沿用原邀约房源信息。

成功返回 `inviteNo`、`inviteId`、`shareToken`、`expiresAt`。`shareToken` 只在创建成功时返回；分享卡片需携带该 token，不能用 `inviteId` 代替。默认 48 小时有效，未过期也可重新发起；同组旧的待授权邀约会被取消。发起邀约时不创建房源，房东授权成功后才创建房源并返回 `resourceId`。

`POST /center/invite/cancel` 请求 `{"id":邀约ID}`，仅发起人可取消。授权前邀约房源信息不进入房源表，也不出现在公开找房结果中。

`GET /center/invite/list` 为经纪人自己的邀请记录接口，不能传入其他经纪人的用户 ID。请求参数 `status`、`page`、`pageSize` 均可选；响应 `data.list[]` 返回房源摘要、`status`/`statusLabel`、到期时间、`viewedCount`（房源详情被查看次数）、`contactViewedCount`（联系方式被查看次数）和 `contactedCount`（实际发起虚拟号呼叫次数），`data.summary` 返回当前筛选条件下三项次数的汇总。接口不返回查看人、联系人的姓名、手机号或微信号。

状态展示规则：未授权且未到期为“待业主授权”，48 小时到期后为“已过期”；授权后房源审核通过且在架为“已上架”，房源下架为“已下架”，房东授权后仍待审核时为“待审核”。`status` 是机器值，页面展示使用 `statusLabel`。

### 3.2 房东查看、上传图片并授权

1. `GET /center/invite/public?token=<shareToken>`：无需登录；返回 `inviteNo`、`status`、`expiresAt`、`canAuthorize` 和 `resource`（含房源要素与 `attachments`）。`canAuthorize=false` 时不要提交授权。
2. 如需换图，`POST /center/invite/image`，`multipart/form-data` 字段 `token`、`file`；返回 `data.url`。仅接受有效邀约、JPEG/PNG/WebP，单张不超过 10 MB。上传后在 `attachments.house` 中组装 `{name,url}`。已回显的原邀约图片也可保留；不能引用其他邀约上传的图片。
3. 小程序先调用 `POST /center/invite/phone` 完成手机号授权和房东登录，再携带返回的房东 JWT 调用 `POST /center/invite/authorize` 发布房源：

第一步请求 `POST /center/invite/phone`，提交 `shareToken`、`openidCode`、`mobileCode`，成功返回 `data.maskedPhone` 和 `data.token`。此时只完成房东账号识别或创建及登录，不创建房源。

```json
{
  "shareToken": "创建邀约返回的token",
  "price": 1500,
  "publicPhone": "13800000000",
  "commissionEnabled": true,
  "commissionAmount": 200,
  "promiseAccepted": true,
  "attachments": {"house": [{"name": "房源图", "url": "原图或本邀约上传的地址"}]}
}
```

第二步请求头携带第一步返回的房东 JWT（`x-token`），请求体提交以下字段：

授权请求字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `shareToken` | string | 是 | 经纪人创建邀约时返回的凭证。 |
| `promiseAccepted` | boolean | 是 | 必须同意承诺。 |
| `price` | number | 否 | 大于 0 时更新租金，0 表示不改。 |
| `publicPhone` | string | 否 | 对外电话；未填写时使用微信授权手机号。 |
| `commissionEnabled` | boolean | 否 | 是否有佣金。 |
| `commissionAmount` | number | 条件必填 | 开启佣金时必须大于 0。 |
| `attachments` | object | 否 | 省略沿用原图；空对象清空；最多 9 张。 |

授权成功响应字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `data.result.inviteNo` | string | 已授权的邀约编号。 |
| `data.result.resourceId` | number | 房源 ID。 |
| `data.result.authorizedAt` | string | 授权时间，格式 `YYYY-MM-DD HH:mm:ss`。 |
| `data.result.maskedPhone` | string | 脱敏授权手机号。 |
| `data.result.virtualNumber` | string | 虚拟号；未开通时为空。 |
| `data.token` | string | 第一步返回的房东登录 token。 |

第二步的 `shareToken` 和承诺勾选为必要字段；`publicPhone` 未填时使用第一步授权手机号，选择有佣金时金额需大于 0。`attachments` 不传沿用原图，传 `{}` 清空；当前上限 9 张。不要提交 `openid` 和 `mobile` 来冒充身份，服务端从房东 JWT 读取身份。

第一步 `/center/invite/phone` 成功返回 `data.maskedPhone` 和 `data.token`，此时邀约仍是待授权状态，不创建房源。第二步请求头携带该 token，提交 `shareToken`、承诺和房源信息；成功返回 `data.result`（`inviteNo`、`resourceId`、`authorizedAt`、`maskedPhone`、`virtualNumber`）。成功授权后房源进入待审核，不能展示为已上架。

邀约状态：`pending_owner_auth` 待授权、`authorized` 已授权、`expired` 已过期、`failed` 失败、`cancelled` 已取消。以 `canAuthorize` 和服务端响应为准，客户端倒计时只作展示。

### 3.3 房东我的房源

第一步 `/center/invite/phone` 返回的 `data.token` 是后续房东端的统一登录凭证。前端应保存它，并在房东发布、房源管理、实名、弹窗和退出等操作请求中放入请求头 `x-token: <data.token>`；不要继续使用经纪人 token，也不要把 `shareToken` 当作登录 token。`/center/invite/public` 和 `/center/invite/image` 仍是授权前的公开邀约接口，只使用 `shareToken`。房东退出登录后清除本地 token；token 过期或失效时，使用 `/wx/login` 重新获取房东 token，不需要重复提交已完成的邀约授权。

均使用房东 token：

| 接口 | 参数 | 说明 |
| --- | --- | --- |
| `POST /landlord/house/my` | `{"page":1,"pageSize":10}` | 分页返回房东房源；条目含 `id`、`xiaoqu`、`doorNo`、`price`、`stateLabel`、`commissionEnabled`、`commissionAmount`、`attachments`。 |
| `POST /landlord/house/edit` | `{"id":101,"price":1600,"commissionEnabled":true,"commissionAmount":200,"attachments":{"house":[{"name":"图","url":"地址"}]}}` | 仅本人；图片最多 6 张。图片字段不传保持，传空对象清空。编辑不改变上下架和审核状态，保存后刷新详情。 |
| `POST /landlord/house/offShelf` | `{"id":101,"rentalPeriod":"one_year"}` | 签约周期必传，下架后联系方式及虚拟号应失效。 |
| `POST /landlord/logout` | 无，需房东 token | 作废当前 token；退出后前端清除本地登录状态。 |
| `GET /landlord/profile` | 无 | `identityStatus`、`identityVerified`、`publicPhoneMasked`、`firstAuthorizedAt`。 |

`rentalPeriod`：`not_rent` 不租了、`under_1_year` 1～11 个月、`one_year` 1 年、`over_1_year` 1 年以上。房东房源 `stateLabel` 当前返回中文：`待审核`、`已上架`、`已下架`、`未通过`。房东端实名为可选，认证接口见 2.1。

房东编辑的 `price` 只有大于 0 才更新；省略或传 0 保持原价。`commissionEnabled` 和 `commissionAmount` 可分别省略以保留原值；若最终状态为有佣金，金额必须大于 0，且房源须有有效授权佣金记录。列表 `updatedAt` 是服务端格式化的 `YYYY-MM-DD HH:mm:ss` 字符串。

## 4. 会员和权益

### 4.1 入口和展示

后台数据表使用 `membership_level_packages`（会员套餐配置）、`membership_benefit_packages`（权益包配置）、`membership_user_level_packages`（用户会员记录）、`membership_user_benefits`（用户权益批次）和 `membership_user_benefit_records`（权益变动记录）。

经纪人 token：

- `GET /center/membership/feature`：`data.membershipEnabled`，默认 `false`。仅决定会员中心入口是否展示；不要据此删除已购权益。
- `GET /center/membership/center`：`data.membership`、`entitlements`、`lots`、`plans`、`packages`、`expiringSoon`。无有效会员时 `membership` 可为 `null`；`lots` 和 `expiringSoon` 可能为 `null`。
- `GET /center/membership/usage`：只返回按权益类型索引的汇总对象，适合房源管理页读取额度。

`membership` 包含 `planCode`、`planName`、`startsAt`、`expiresAt`、`status`、`daysRemaining`；日期可能为空。`entitlements` 的 key 包括 `publish_slot`（同时在架槽位）、`promotion_slot`（推广槽位）、`landlord_contact`（直租查看次数）；可能没有某个 key，缺失需兼容。每项含 `total`、`used`、`allocated`、`remaining`、`membershipRemaining`、`packageRemaining`、`nextExpireAt`。

示意：

```json
{
  "membership": {"planCode":"示例编码","planName":"初级会员","startsAt":"2026-11-01T00:00:00+08:00","expiresAt":"2026-12-01T00:00:00+08:00","status":"active","daysRemaining":12},
  "entitlements": {"publish_slot":{"entitlementType":"publish_slot","total":30,"used":0,"allocated":7,"remaining":23,"membershipRemaining":13,"packageRemaining":10,"nextExpireAt":"2026-12-01T00:00:00+08:00"}},
  "lots": [], "plans": [], "packages": [], "expiringSoon": []
}
```

上述是 `data` 示意；具体商品编码、价格和额度以接口为准。录房包和直租查看包允许多次购买、各批次独立到期；不要只保存最后购买的一包或将不同类型额度混算。录房和推广是并发槽位，下架释放；直租查看是次数。同一类型会员额度优先，再用独立包。房源是否因到期下架由后端任务决定。槽位型权益批次明细的占用与剩余是按当前实际房源数分摊的展示值，不代表房源与有效批次的绑定关系。

### 4.2 后台线下收款与商品

小程序没有在线支付/下单接口。后台登记 `POST /house/membership/payment`（JWT + Casbin）：

```json
{
  "userId": 123,
  "productType": "package",
  "productCode": "后台商品列表返回的编码",
  "amount": 1000,
  "paymentDate": "2026-11-18",
  "startsAt": "2026-11-18",
  "durationDays": 45,
  "remark": "线下收款",
  "voucherUrl": "",
  "idempotencyKey": "前端生成的本次收款唯一标识"
}
```

`productType` 为 `membership` 或 `package`；`amount` 单位**分**；日期格式 `YYYY-MM-DD`；`startsAt` 可省略，`durationDays=0` 使用商品配置。用户、商品、收款日期、幂等键为请求必填；独立包需要有效付费会员。每一笔新收款使用新的唯一 `idempotencyKey`，同一笔请求重试必须复用原键；同一用户同一天可购买多个相同商品，不要仅用用户+商品+日期生成唯一键。返回 `payment`、`membership`、`lots`、`replayed`，`replayed=true` 表示命中原请求，不是再次开通。

后台其他接口：

| 接口 | 参数及作用 |
| --- | --- |
| `GET /house/membership/product/list` | 返回 `plans`、`packages`，包含后台可见商品。 |
| `POST /house/membership/plan/save` | 提交会员套餐对象；`code`、`name`、`planType`、`durationDays`、`rentContactQuota`、`publishQuota`、`promotionQuota`、`price`、`enabled` 等，价格单位分。 |
| `POST /house/membership/package/save` | 提交权益包对象；`code`、`name`、`packageType`、`entitlementType`、`quantity`、`durationDays`、`price`、`enabled` 等。 |
| `POST /house/membership/payment/list` | `{"userId":123,"page":1,"pageSize":10}`，`userId` 可省略。 |
| `GET /house/membership/user?userId=123` | 查看用户当前会员、权益汇总和批次。 |
| `POST /house/membership/payment/cancel` | `{"paymentId":123,"reason":"原因"}`；已使用权益受后端限制，不能由前端绕过。 |

## 5. 公司、弹窗与后台管理

### 5.1 公司

| 接口 | 请求/结果 |
| --- | --- |
| `GET /center/company/list?keyword=...` | 查询启用中的公司；`keyword` 按公司名称模糊搜索，返回公司 `ID`、`name` 等，最多 50 条。 |
| `POST /center/company/apply` | 经纪人申请加入公司：`{"companyId":1,"name":"张三","phone":"13800000000","remark":""}`；成功返回 `data.requestId` 和 `data.status=pending`。 |
| `GET /center/company/my` | 返回 `company`、`member`、`isAdmin`、`joinStatus`、`application`。`joinStatus` 为 `approved`（已加入）、`pending`（申请或后台邀请待审核）或 `none`（未申请）；待审核时 `company` 返回申请目标公司，`member` 仍为 `null`，`application` 返回申请的 `ID`、`companyId`、`companyName`、`applicantName`、`applicantPhone`、`source`、`status` 等信息。前端优先按 `joinStatus` 判断是否展示申请框，不能把 `company` 非空直接当作已加入，需同时看 `member` 或 `joinStatus`。 |
| `GET /center/company/members` | 当前用户所属公司的成员列表。 |
| `POST /center/company/joinRequests` | 公司管理员请求 `{"page":1,"pageSize":10,"status":"pending"}`，查询本公司的加入申请和运营后台邀请。 |
| `POST /center/company/review` | 公司管理员请求 `{"requestId":1,"approve":true}`；`approve` 必传，`false` 可带 `reason`。 |
| `POST /center/company/removeMember` | 公司管理员请求 `{"userId":123}`，不能移除公司管理员。 |

经纪人先按名称模糊搜索并选择已有的启用公司，将选中公司的 `ID` 作为 `companyId` 提交，同时填写真实姓名 `name` 和 11 位手机号 `phone`。申请人身份取自经纪人登录态，填写的姓名和手机号供公司管理员核对。审核通过前不会加入公司；一个用户最多属于一家公司。

审核列表 `data.list[]` 包含 `ID`、`companyId`、`userId`、`companyName`、`applicantName`、`applicantPhone`、`source`、`inviterId`、`status`、`nickName`、`phone`。其中 `source=agent_apply` 为经纪人申请，`source=admin_invite` 为后台邀请；`applicantName`、`applicantPhone` 是申请时填写的信息，`phone` 是账号手机号。状态为 `pending`、`approved` 或 `rejected`。公司停用或用户已加入其他公司时不能通过；重复审核返回失败。

| 审批字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `requestId` | number | 是 | 邀请列表返回的 `ID`。 |
| `approve` | boolean | 是 | `true` 通过并加入；`false` 拒绝。 |
| `reason` | string | 否 | 拒绝时填写的原因。 |

同一公司存在该用户待审核申请或邀请时不能重复提交；同一账号可以有不同公司的待审核记录，一家公司审批通过后，其他记录不能再通过，公司管理员仍可拒绝。历史无来源的申请不自动纳入本次审核列表。

#### 运营后台公司管理

以下接口使用后台 token，并需配置对应 Casbin 权限。管理员和被邀请人必须是已存在的系统用户，可用用户 ID 或手机号指定，两个字段只能选一个；当前后端尚未额外校验该账号是否具备经纪人资格。后台邀请创建待审批申请，不发送短信；公司管理员可在后台或小程序审批。新增的后台审核接口需要同步 API 并给对应角色配置权限，且登录用户必须是该公司的管理员。

| 接口 | 请求 | 成功返回及规则 |
| --- | --- | --- |
| `POST /house/company/admin/joinRequests` | `{"page":1,"pageSize":10,"status":"pending"}` | 公司管理员查看本人所属公司的申请及邀请，返回分页列表。 |
| `POST /house/company/admin/review` | `{"requestId":1,"approve":true,"reason":""}` | 公司管理员审核本公司申请或邀请；通过后成为成员。 |
| `GET /house/company/admin/list` | Query：`keyword`、`status`、`page`、`pageSize`，均可省略。 | `data.list` 每项含公司 `ID`、`name`、`status`、`ownerUserId`、`CreatedAt` 等，以及 `ownerName`、`ownerPhone`、`memberCount`；`status` 空时包含停用公司。 |
| `POST /house/company/admin/create` | `{"name":"公司名称","ownerUserId":123}`，也可将 `ownerUserId` 替换为 `"ownerPhone":"手机号"`。 | `data.companyId` 为新公司 ID；指定管理员自动加入公司，已有公司成员不能再担任新公司管理员。 |
| `POST /house/company/admin/status` | `{"companyId":1,"status":"disabled"}`；启用传 `active`。 | `data: {}`；停用不删除已有成员，但不允许添加新成员。 |
| `GET /house/company/admin/members` | Query：`companyId=1`。 | `data` 为成员数组；每项包含 `userId`、`nickName`、`phone`、`role`、`joinedAt`。 |
| `POST /house/company/admin/member/invite` | `{"companyId":1,"userId":123}`，也可将 `userId` 替换为 `"phone":"手机号"`。 | 返回 `data.invitationId` 和 `data.status=pending`；审批通过前不加入公司。公司停用、用户已加入公司或存在同公司待审批邀请时返回失败。 |
| `POST /house/company/admin/member/remove` | `{"companyId":1,"userId":123}`，也可使用 `phone`。 | `data: {}`；不能移除公司管理员。 |

公司 `status` 为 `active` 或 `disabled`；成员 `role` 为 `admin` 或 `member`。手机号若匹配多个已有账号，接口会要求使用用户 ID；不创建账号。后台写操作接入现有操作记录中间件。

创建公司请求字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `name` | string | 是 | 公司名称；去除首尾空格后校验。 |
| `ownerUserId` | number | 与 `ownerPhone` 二选一 | 已存在的管理员用户 ID。 |
| `ownerPhone` | string | 与 `ownerUserId` 二选一 | 已存在的管理员手机号。 |

成员操作和状态请求字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `companyId` | number | 是 | 目标公司 ID；成员查询放在 query，写操作放在 JSON body。 |
| `status` | string | 状态接口必填 | `active` 启用，`disabled` 停用。 |
| `userId` | number | 成员操作与 `phone` 二选一 | 已存在的用户 ID。 |
| `phone` | string | 成员操作与 `userId` 二选一 | 已存在的用户手机号。 |

后台发起邀请的成功响应：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `data.invitationId` | number | 待审批邀请 ID，对应小程序审批的 `requestId`。 |
| `data.status` | string | 新建时为 `pending`。 |

### 5.2 首页弹窗

经纪人请求 `GET /center/popup/active?sessionId=<本次会话标识>`，房东请求 `GET /landlord/popup/active?sessionId=...`。返回 `data=null` 表示不展示；有数据时包含 `version`、`title`、`contentJson` 等字段，其中 `contentJson` 是 JSON 字符串，需解析并兼容异常或空内容。

关闭分别调用 `POST /center/popup/close` 或 `POST /landlord/popup/close`，请求 `{"version":1,"sessionId":"本次会话标识"}`。前端应在本次打开期间生成并复用 `sessionId`；如果查询时不传，服务端会生成，但返回的弹窗对象不包含该生成值，前端无法可靠地用同一会话 ID 调关闭接口，因此建议始终传入。

后台 `POST /house/popup/save` 可传 `title`、`lines`、`images`、`audience`、`maxShowCount`、`enabled`、`startsAt`、`endsAt`；其中时间参数使用服务端本地时间格式 `YYYY-MM-DD HH:mm:ss`，可省略。`GET /house/popup/list?page=1&pageSize=10` 查询；`POST /house/popup/toggle` 请求 `{"id":1,"enabled":true}`。

### 5.3 运营后台常用接口

| 接口 | 关键参数 |
| --- | --- |
| `POST /house/invite/admin/qualification` | `{"userId":123,"enabled":true}`，单独开通/关闭邀约资格。 |
| `GET /house/invite/admin/list` | `status`、`inviterUserId`、`resourceId`、`start`、`end`、分页；日期格式 `YYYY-MM-DD`。 |
| `GET /house/identity/admin/list` | `userId`、`identityType`、`result`、`keyword`、日期、分页；返回脱敏实名记录。 |
| `POST /house/identity/admin/delete` | `{"id":实名记录ID}`；删除后用户实名状态需要重新查询。 |
| `GET /house/feature/list` | 后台开关列表。 |
| `POST /house/feature/toggle` | `{"key":"membership_enabled","enabled":true}`；多实例可能有最多约 30 秒缓存延迟。 |
| `POST /house/statistics/dashboard` | `{"start":"2026-11-01","end":"2026-11-30"}`，两端日期均包含。 |
| `GET /house/audit/list` | 可按 `objectType`、`objectId`、`eventType`、`operatorId`、`source`、`reason`、`requestId`、日期、分页筛选。 |
| `GET /house/audit/timeline` | `objectType`、`objectId`、`limit`。 |
| `GET /house/audit/indexSyncStatus?resourceId=101` | 房源搜索索引同步状态。 |
| `POST /house/approvalState` | `{"ids":[101],"state":1}`，`1` 通过、`2` 不通过；实际以当前接口校验和返回为准。 |

审核驳回目前只接受房源 ID 和状态，没有驳回原因字段和原因记录；如页面要求必填驳回原因，目前不能声称后端已支持，需待接口修复后联调。

以下为已有后台房源接口的本期变化；房源字段具体含义见 2.2 节“房源对象的本期新增出参”。

| 接口 | 新增入参 | 新增出参 | 行为变化 |
| --- | --- | --- | --- |
| `POST /house/create` | 房源模型新增 `short_price`、`short_commission` 等字段；实际可控范围以后端处理为准。长租仍用原有 `price`、`commission_price`。 | 无；成功仍为 `data: {}`，不返回 `resourceId`。 | 普通在架房源受实名与额度约束。 |
| `POST /house/edit` | 模型新增字段，但当前不保存请求中的短租字段。 | 无；成功仍为 `data: {}`。 | 零值保存存在 2.2 节所述限制。 |
| `POST /house/my` | 无。 | `data.list[]` 新增 [房源新增字段](#房源对象的本期新增出参)。 | `publishQuotaTotal`、`publishQuotaUsed`、`publishQuotaRemain` 是已有字段；总量来源改为有效权益。 |
| `POST /house/state` | 无，仍为 `ids`、`state`。 | 无。 | `1` 上架、`2` 下架，与后台旧版一致；状态变化涉及额度占用及释放。 |
| `POST /house/approvalState` | 无，仍为 `ids`、`state`，没有原因字段。 | 无。 | `1` 通过并上架、`2` 驳回并下架；上架受额度等约束。 |
| `GET /house/view` | 无。 | `data` 新增 [房源新增字段](#房源对象的本期新增出参)。 | 旧字段保留。 |
| `POST /house/list`、`POST /house/statis/list`、`POST /house/statis/all` | 无。 | `data.list[]` 新增 [房源新增字段](#房源对象的本期新增出参)。 | 旧分页结构和原有字段保留；两个统计路由使用同一处理函数。 |

后台房源路由以实际注册的 `/house/create`、`/house/edit`、`/house/my` 为准；当前部分 Swagger 注释仍写 `/api/house/...`，不要将它与部署代理前缀重复拼接。

## 6. 联调建议顺序与检查清单

1. 部署环境确认服务地址、`router-prefix`、后台 Casbin 权限和各角色测试账号；先验证 token、响应包装及刷新头。
2. 经纪人实名 → 查询入口与权益 → 普通房源录入 → 保存私有电话 → 查询/编辑/刷新/上下架 → 推广与替换；分别验证未实名、无权限、无额度和越权。
3. 开通邀约资格 → 创建邀约 → 房东公开查看 → 上传图片 → 两个微信 code 授权 → 待审核 → 后台审核 → 房东房源管理；确认授权后 token 缺失时通过统一登录恢复，以及房东退出后重新登录。
4. 后台登记会员与多次权益包 → 校验额度汇总、续费、到期后按有效总容量核算以及超额时按最近上架或推广顺序处理；对同一笔登记重试确认 `replayed`，对新购买使用新幂等键。
5. 联调地图、详情、分享和搜索索引；验证匿名、不同经纪人和房东对备注、门牌、联系方式的可见性。
6. 最后联调公司、弹窗、后台配置与统计。虚拟号接入后单独验证取号、呼叫、24 小时去重与下架失效。

## 7. 本期接口索引

以下索引根据当前 Swagger 的本期标识整理，路径已按已注册路由修正后台 `/api/house` 注释差异；字段和典型调用以正文和服务实现为准。`新增` 表示相对 `origin/feature-v2` 新增的 Swagger 接口，`变更` 表示本期已有接口行为变化。

### 小程序与房东端

| 方法 | 实际路由 | 标识 | 用途 |
| --- | --- | --- | --- |
| GET | `/center/company/list` | 新增 | 可选择的公司列表 |
| POST | `/center/company/joinRequests` | 新增 | 公司管理员查看后台邀请 |
| POST | `/center/company/review` | 新增 | 公司管理员审批后台邀请 |
| GET | `/center/company/members` | 新增 | 公司成员列表 |
| GET | `/center/company/my` | 新增 | 我的公司 |
| POST | `/center/company/removeMember` | 新增 | 移除成员（管理员） |
| POST | `/center/house/call` | 新增 | 使用呼叫凭证联系房东 |
| POST | `/center/house/call/token` | 新增 | 申请虚拟号呼叫token |
| POST | `/center/house/create` | 变更 | 创建房源 |
| POST | `/center/house/del` | 变更 | 删除房源 |
| POST | `/center/house/edit` | 变更 | 编辑房源 |
| POST | `/center/house/listByXiaoqu` | 变更 | 分页获取指定小区房源列表 |
| GET | `/center/house/mobile` | 变更 | 获取房源手机号（房东房源扣查看次数） |
| POST | `/center/house/my` | 变更 | 我的房源列表 |
| GET | `/center/house/private-phone` | 新增 | 获取本人录入的私有房东电话 |
| POST | `/center/house/private-phone` | 新增 | 保存找房超市私有房东电话 |
| POST | `/center/house/promote` | 新增 | 开启、取消或替换房源推广 |
| POST | `/center/house/refresh` | 新增 | 刷新房源，续一个完整的展示窗口 |
| POST | `/center/house/share/list` | 变更 | 通过分享token和小区ID获取点位下房源列表（支持筛选） |
| POST | `/center/house/share/map` | 变更 | 通过分享token获取地图点位列表（支持筛选） |
| POST | `/center/house/state` | 变更 | 房源上下架 可批量 |
| GET | `/center/house/view` | 变更 | 查看房源详情（房东房源隐藏门牌号） |
| POST | `/center/house/xiaoquAgg` | 变更 | 地图聚合查询房源小区列表 |
| POST | `/center/house/xiaoquPromotionAgg` | 新增 | 地图聚合查询小区急租数量 |
| POST | `/center/house/xiaoquAggList` | 变更 | 地图查询指定条件房源列表 |
| GET | `/center/identity/profile` | 新增 | 查看实名档案（经纪人） |
| POST | `/center/identity/verify` | 新增 | 提交实名核验（经纪人） |
| POST | `/center/invite/authorize` | 新增 | 房东授权房源 |
| POST | `/center/invite/cancel` | 新增 | 经纪人取消邀约 |
| POST | `/center/invite/create` | 新增 | 经纪人创建房东邀约 |
| POST | `/center/invite/image` | 新增 | 房东通过有效邀约上传房源图片 |
| GET | `/center/invite/public` | 新增 | 按分享token获取授权页数据 |
| POST | `/center/invite/phone` | 新增 | 邀约场景手机号授权、房东账号登录并返回房东 JWT |
| GET | `/center/membership/center` | 新增 | 会员中心 |
| GET | `/center/membership/feature` | 新增 | 获取会员中心入口状态 |
| GET | `/center/membership/usage` | 新增 | 会员权益剩余量 |
| GET | `/center/popup/active` | 新增 | 获取当前可展示的弹窗 |
| POST | `/center/popup/close` | 新增 | 记录用户关闭弹窗 |
| POST | `/landlord/house/edit` | 新增 | 房东编辑自己的房源 |
| POST | `/landlord/house/my` | 新增 | 房东查看自己的房源列表 |
| POST | `/landlord/house/offShelf` | 新增 | 房东下架自己的房源 |
| GET | `/landlord/identity/profile` | 新增 | 查看实名档案（房东） |
| POST | `/landlord/identity/verify` | 新增 | 提交实名核验（房东） |
| GET | `/landlord/profile` | 新增 | 房东查看自己的档案 |

### 统一登录

| 方法 | 实际路由 | 标识 | 用途 |
| --- | --- | --- | --- |
| POST | `/wx/login` | 变更 | 经纪人和房东统一微信登录 |
| POST | `/wx/getMobile` | 变更 | 微信手机号授权登录兼容经纪人和房东 |
| POST | `/landlord/logout` | 新增 | 房东退出登录并作废当前 token |

### 运营后台

| 方法 | 实际路由 | 标识 | 用途 |
| --- | --- | --- | --- |
| POST | `/house/approvalState` | 变更 | 批量审核房源 |
| GET | `/house/audit/indexSyncStatus` | 新增 | 房源索引同步状态 |
| GET | `/house/audit/list` | 新增 | 操作记录列表 |
| GET | `/house/audit/timeline` | 新增 | 对象操作时间线 |
| GET | `/house/company/admin/list` | 新增 | 公司列表（后台） |
| POST | `/house/company/admin/create` | 新增 | 后台创建公司并指定管理员 |
| POST | `/house/company/admin/status` | 新增 | 后台启用或停用公司 |
| GET | `/house/company/admin/members` | 新增 | 后台查看指定公司成员 |
| POST | `/house/company/admin/member/invite` | 新增 | 后台发起邀请，待公司管理员审批 |
| POST | `/house/company/admin/member/remove` | 新增 | 后台移除公司成员 |
| POST | `/house/create` | 变更 | 后台创建房源 |
| POST | `/house/edit` | 变更 | 后台编辑房源 |
| GET | `/house/feature/list` | 新增 | 查询功能开关 |
| POST | `/house/feature/toggle` | 新增 | 修改功能开关 |
| POST | `/house/identity/admin/delete` | 新增 | 删除实名记录（后台） |
| GET | `/house/identity/admin/list` | 新增 | 实名记录列表（后台） |
| GET | `/house/invite/admin/list` | 新增 | 邀约列表（后台） |
| POST | `/house/invite/admin/qualification` | 新增 | 设置经纪人的邀约资格 |
| POST | `/house/membership/package/save` | 新增 | 保存独立权益包配置 |
| POST | `/house/membership/payment` | 新增 | 登记线下收款并开通权益 |
| POST | `/house/membership/payment/cancel` | 新增 | 作废线下收款 |
| POST | `/house/membership/payment/list` | 新增 | 收款记录查询 |
| POST | `/house/membership/plan/save` | 新增 | 保存会员套餐配置 |
| GET | `/house/membership/product/list` | 新增 | 商品配置列表 |
| GET | `/house/membership/user` | 新增 | 查看某个用户的权益明细 |
| POST | `/house/my` | 变更 | 后台我的房源列表 |
| GET | `/house/popup/list` | 新增 | 弹窗版本列表 |
| POST | `/house/popup/save` | 新增 | 保存弹窗版本 |
| POST | `/house/popup/toggle` | 新增 | 启用或停用弹窗版本 |
| POST | `/house/state` | 变更 | 房源上下架 可批量 |
| POST | `/house/statistics/dashboard` | 新增 | 数据中心统计 |

房东弹窗的 `GET /landlord/popup/active` 和 `POST /landlord/popup/close` 是实际注册路由，与经纪人弹窗复用处理函数，但当前 Swagger 只标注了 `/center/popup/*`。

正文还涉及未纳入上述本期 Swagger 标识索引的既有接口：`POST /base/sendSms`、`POST /center/house/share`。这些路径和用途以正文及当前路由为准。
