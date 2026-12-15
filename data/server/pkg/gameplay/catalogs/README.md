# 活动配置维护

配置由 Go `embed` 编译到程序中。修改 JSON 后必须重新测试、构建和发布服务程序；仅替换服务器 JSON 不会生效。客户端配置缓存标识按最终配置内容计算。

| 文件 | 职责 |
| --- | --- |
| `activities.json` | 40 个通用活动的身份、开放规则、基础任务和原有商品 |
| `civilization_funds.json` | 原生54类文明基金覆盖（含保留801、53个新增实例）；每期进度源、奖励、价格及前置链 |
| `promotional_activities.json` | 267特惠礼包13商品、104 child5星河礼遇12累充档；与40基础及53基金实例合计95定义 |
| `treasure_hunting.json` | 破阵探宝12阶段及消耗、前两阶段自选、后续固定大奖索引；大奖读取共用奖池 |
| `chinese_chess.json` | 垓下之战棋子分值、原生皮肤、评价奖励、复活及棋局参数 |
| `team_west_land.json` | 凿空西域事件、章节奖和原生地图绑定；服务端实际探索与奖励同源 |
| `evergrande_business.json` | 宅地风云已支持的买卖营业事件、客户、NPC和地段词条 |
| `season.json` | 赛季任务进度源、积分梯度、基金及模块结算奖励 |
| `six_camp_catalog.json` | 六营五活动的商品、军功成就、排行及参与奖励；沿用真实世界进度和冻结账本 |
| `activity_offers.json` | 按 activityId 扩充礼包、商店与兑换；含价格、限购、每日重置和奖励 |
| `activity_reward_pools.json` | 抽取、转盘、自选等原生玩法的奖励池；预览和发奖共用 |
| `zhuolu_equipment.json` | 逐鹿43件原生物品的装备属性、掉落等级/权重及类别权重；展示、真实招募和战力共用 |
| `five_hill.json` | 五岳6棋盘124格的事件、实际奖励/积分、24参数及5组皮肤产出绑定；商品仍在活动商品目录 |
| `privilege_cards.json` | 卡商品与权益、期限、解锁条件的映射；价格沿用原生 MallConfig/RechargePrice |
| `invitation_rewards.json` | 好友邀请10档条件及奖励，预览与实际领取同源 |
| `special_activity_rewards.json` | 独立玩法的任务、商店、奖档及参数；字段按玩法分组 |
| `../activity_rank_catalog.json` | 通用排行六档奖励、展示人数、联盟与盟主名称 |

## 调整规则

- 奖励使用有效物品 `Item` 和正整数 `Count`。嵌套奖励槽代表原生选择结构，不能随意展开成所有物品同时发放。
- 保留已发布活动、任务、商品 ID 和奖池已有索引。它们关联购买次数、领取记录和客户端选项；修改其语义可能影响已有账号。
- 新增里程碑使用独立 ID；`SourceID` 引用原目标的权威进度，`Target` 为递增阈值。不能通过增加客户端显示进度代替服务端条件。
- 五岳 `param[0]=5` 专用于知己皮肤兑换，奖励首项必须匹配 `MateSkin.need_item`；普通材料兑换使用礼包分类2。`SkinBindings` 声明商城/碎片/棋盘关系，修改商品或事件时须同步并通过绑定测试。现有地图版本1固定六张棋盘及原格子/跳转编号；公共事件1111跨棋盘共享同一奖励，不能配置成预览与落地不同。事件奖励调整不重置既有旅程或购买账本。
- 扩展商品 ID 使用 101–999 的未占用值；`daily` 决定限购是否每天重置。价格与奖励必须同步验收实际扣款和到账。
- 奖池 `Weight` 按对应玩法解释。自选、保底等池可以使用 0，不能一概改成随机权重。固定八格转盘等原生布局不能任意加格。
- 破阵探宝保持36格和原前两阶段自选下标；`BigIndex`为共用大奖池的零基索引，必须存在。超出配置最高阶段时沿用最后阶段，不能通过缩短目录重置已有存档。
- 逐鹿装备保留旧物品 ID 与属性；`type` 分别为将、兽、道器，`dropLevel` 为招募等级闭区间。当前装备支持原生 `effectType=1` 的四个相邻方向，`effectMode` 必须与方向一致；不能仅改客户端效果而不扩展服务端结算。棋盘保持原生5×5、中心12，满级仍是50；验证使用 `TestZhuolu` 和 `verify-zhuolu-equipment-client.cjs`。
- 通用排行奖档连续覆盖 1–100；展示角色只丰富榜单，不参与权威结算、玩家奖励或赛事对阵。
- 特殊玩法通过各自协议领取奖励，例如九霄竞猜读取竞猜状态，不能伪装成通用任务领奖。
- type105文明基金为常驻权益，购买、领取、最高已观察进度跨周保留；现存801账本原样承接，不重置旧领取。前一期免费和高级奖励全部领取后才能购买/领取后续基金，普通领取接口也校验前置。原生ActivityFund决定入口资源及子类型，不自创客户端类别。
- 原有完整地图、技能、等级和赛事表继续复用。这里集中维护本地运营规则，不代表还原原服数值。

## 修改后验证

在 `server` 目录运行对应的 Go 测试（ActivityCatalog、ExpandedActivity、PrivilegeCard、SpecialActivityCatalog，以及被改玩法的测试）。必须覆盖不足条件、实际扣款发奖、重复请求和重载保存。

用 `TestActivityFrameworkCatalogAndWire` 导出夹具：环境变量 `SHIGUANG_ACTIVITY_WIRE_FIXTURE` 指定输出路径；相对路径以测试包 `server/pkg/gameplay` 为起点。项目根目录运行 `node tools/verify-activity-client.cjs <夹具路径>`，使用原生客户端解析器检查配置。商品和通宝流程另有 `verify-expanded-activity-catalog.cjs`、`verify-tongbao-client.cjs`。

最后在隔离测试账号上打开实际活动页面，检查多物品显示、购买、领奖和重登；不得把测试账号、测试时钟或本地资产夹具发布到线上。发布前备份原程序，回滚程序时保留玩家已合法领取的奖励和防重记录。

六营补充维护：`six_camp_catalog.json` 控制五套12商品、9成就及812/859/860/861双榜6档奖励。812双榜144小时冻结；三变体战斗关闭24小时冻结，均144–168小时领奖。不可通过增加10001/10002奖励或修改士气倍率假冒未实现的晋级/战斗机制。修改目录后运行TestSixCampCatalog、TestSixCampRankRewardSettlement、TestSixCampUnentered以及对应Registry回归；SHIGUANG_SIX_CATALOG_WIRE导出后用tools/verify-six-camp-catalog.cjs执行原生消费。

## 赛季运营目录（858）

`season.json`维护4类真实成长来源及本地积分系数/上限、80条目标和2个基金商品。`Sources`的ScoreType使用原生SeasonActivityScoreType；目标Source引用Sources.ID，按实际属性读取。Type125为已领取任务玉璧累计，546为评分成就，557为基金，547/548为成长/玩法模块结算。模块Max是包含端点的本档最大值，0代表末档无上限；同一次赛季结算只能领匹配档。新增奖励必须是存在Item，不能将普通材料配置成皮肤。

结算读取最后保存的活跃快照；不按玩家在结算期的新成长重新抬档。基金为周期权益且仅使用玉璧购买。积分系数为本地运营设计，原生评分表仅提供类别/展示关系，不宣称原服公式。修改后运行TestSeason及verify-season-catalog-client.cjs，再重新构建服务端。
