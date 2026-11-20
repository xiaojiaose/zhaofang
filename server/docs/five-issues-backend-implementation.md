# 五项验收问题后端调整说明

## 接口对接

- `GET /center/membership/feature`：返回 `membershipEnabled`。默认关闭；只控制会员入口展示，不停用已发放权益或后台收款。原有会员中心及权益查询接口保留。
- `POST /center/house/create`：成功后 `data.resourceId` 返回房源 ID。`remarks` 仅允许有找房超市资格的经纪人录入。
- `POST /center/house/edit`：`remarks` 未传保留原值，传空字符串清空；仅有找房超市资格的经纪人可提交该字段。
- `POST /center/house/private-phone`：传 `resourceId` 和 `phone`，保存或清除（空字符串）本人的私有房东电话；`GET /center/house/private-phone?id=...` 仅向有资格的录入人返回 `phone` 和 `maskedPhone`。号码单独明文存储，接口不使用会记录请求和响应正文的操作日志中间件。现有普通联系人接口继续使用原 `phone` 字段。新建房源后调用私有电话接口；两个请求并非同一事务，调用失败时客户端应提示重试。
- `POST /center/invite/image`：带有效邀约 `token` 和图片文件的 multipart 请求，返回图片 URL；支持 JPEG/PNG/WebP，单张不超过 10 MB。`GET /center/invite/public` 返回已有图片；`POST /center/invite/authorize` 可通过 `attachments` 提交原邀约图片或本邀约上传的图片。未传沿用原图，空对象清空，授权图片目前沿用邀约上限 9 张。授权保存时记录提交快照，待审核状态不变。
- `POST /landlord/house/edit`：修改租金、图片和佣金不改变上下架及审核状态；事务记录审计，提交后同步搜索索引，失败进入现有重试队列。佣金同步到房源和授权邀约。

## 发布和部署注意

经纪人新建上架和重新上架强制实名；发起邀约仍须实名及独立邀约资格。实名认证已接入阿里云市场数脉身份证二要素接口；在 `config.yaml` 中配置 `identity.app-code` 后启用。未配置或供应商不可用时，未实名经纪人会被拦截。房东授权不强制实名。

启动自动迁移需为房源增加私有电话列、为邀约增加房源信息、上传图片地址和授权房源快照列；邀约图片地址保存在邀约记录中。私有电话按要求明文保存，不依赖虚拟号加密密钥。实名姓名密文及房东虚拟号仍沿用原有密钥配置。不要把原有 `phone` 字段自动回填为私有号码，需先确认历史数据含义。如先前的密文版本已在任何环境保存过私有电话，旧密文列不会被删除，但新版不会读取或自动转换它；发布前应盘点并制定处理方案，避免已有号码不可见。

产品待确认：团队房源与找房超市资格的关系；会员开关关闭时后台操作的范围；实名过渡方案；授权图片上限和能否清空。当前团队房源过滤及后台收款行为维持原状；授权图片暂定最多 9 张并允许清空，最终以产品确认调整。临时上传图片的过期清理尚需运营部署方案；真实微信、对象存储、MySQL 和 ZincSearch 联调仍需在隔离环境完成。

## 阿里云实名认证

服务使用 [阿里云市场数脉身份证二要素](https://market.aliyun.com/detail/cmapi026109) 的 `POST https://eid.shumaidata.com/eid/checkbody`，以表单请求体发送姓名及身份证号，并使用 `Authorization: APPCODE …`。在 `config.yaml` 的 `identity.app-code` 中配置 AppCode，不要把真实凭证写入仓库。若配置为空，可使用环境变量 `ALIYUN_IDENTITY_APPCODE`；两者同时存在时以 `config.yaml` 为准。系统配置查询不返回该字段，后台保存其他系统配置时保留该字段。身份证号仍只用于请求，不写入实名记录或应用操作日志；实名姓名仍使用现有 `virtual-call.phone-encrypt-key` 加密，要求 32 字节。供应商返回 `code=0` 且 `res=1` 才通过；`res=2` 为不一致，`res=3` 为无记录；供应商错误、未知结果和网络故障不标记为认证通过。上线前需要开通商品并用有效凭证在隔离环境完成真实联调。
