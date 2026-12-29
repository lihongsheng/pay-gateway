# 支付单存储演进与实施手册

**第一阶段已实现。** 2026-12-21 改造前只读核对本机 Compose 的 MySQL 8.0.46，下面七张表均只查到 `PRIMARY(id)`。这份结果描述本机，生产环境须重新采集。只有历史清理或单机容量成为瓶颈时，才推进后续阶段。

正文 SQL 用于方案说明，不要在已迁移的库重复执行。示例时间、分片数和验收阈值均为建议值，需按实际流量、保留期及服务目标调整。

### 第一阶段上线说明

- 直连和聚合支付由应用层按商户号、应用号、商户订单号查单，仅在明确查无记录时创建 `Created` 订单。并发建单遇到唯一键冲突后重读原单。收银台支付凭令牌加载已创建的订单，缺单直接返回错误。
- 领域层只接受有主键的订单，核对交易要素和状态后执行风控与选路。风控拒绝或选路失败时保留原状态。只有 `Created` 或 `TempFailed` 订单可以通过条件更新切换到 `Pending`，更新成功的请求才可调用渠道。首次建单与占单分别产生状态事件。
- 安装及已安装服务启动时，支付插件在 AutoMigrate 后调用 [EnsureOrderIndexes](../server/plugin/payment/infrastructure/persistence/migrate.go)，按 [001_order_indexes.sql](../server/plugin/payment/infrastructure/persistence/001_order_indexes.sql) 补齐索引。以代码为准，实际退款号采用 `uk_ro_refund` 唯一索引，另为消费记录建立 `uk_payment_event(event_id,event_type,consumer)`。MySQL 8.0.16 及以上支持本次使用的 CHECK 约束。建议使用已验证的 8.0.46。
- 升级前核查支付和退款业务键、消费记录三列组合的重复值及空业务键。生产大表先在副本演练，预建同名同定义索引与约束，单实例先升级，禁止旧版写路径与新版并行下单。冲突会阻止启动，MySQL 已完成的 DDL 会保留；人工核对后重启即可续跑。不要直接删除冲突订单。
- 订单列表保留原页码模式。需要按时间倒序游标翻页时，首屏传 `use_cursor=true`，后续保持原筛选范围，并将上页最后一条的 `created_at` 和字符串 `id` 分别传给 `before_time`、`before_id`。兼容原接口的结束时间闭区间。
- 先占单，再调用渠道。未知支付或退款结果保留在途记录，使用原单号主动查单；禁止改号盲重发。退款占额包含成功和在途金额。支付和退款状态事件写入 `payment_order_outbox`，任务每秒最多取 100 条，领取租约一分钟，队列确认后删除。监控积压数量、最早创建时间和队列失败消息。回退旧版前停写并确认事件投递完毕，保留唯一约束及未投递事件。
- 隔离测试见 [TestOrderPhase1](../server/plugin/payment/infrastructure/persistence/order_phase1_test.go)。仅在一次性 MySQL 容器的 `rehearsal` 库使用，加载六张业务表的空结构后设置 `PAYMENT_REHEARSAL=1`。覆盖重复迁移、并发支付与退款、跨商户明细、状态冲突、事件重发及同秒游标。生产容量与真实渠道对账仍需单独验收。

| 阶段 | 解决的问题 | 进入条件 | 暂缓条件 |
| --- | --- | --- | --- |
| 1 · MySQL 单表加索引 | 点查、列表、重复下单和任务扫描 | 缺少匹配索引，扫描行数随历史增长 | 未核实重复单前只做普通索引 |
| 2 · 按月分区 | 热数据范围查询、到期数据批量归档 | 优化后归档仍造成明显复制延迟，或热查询能按时间裁剪 | 点查拿不到创建时间、全局唯一性没有独立保障 |
| 3 · Vitess 分片 | 主库写入、存储、备份恢复超出单机预算 | 峰值回放证明单机无法满足容量和恢复目标，且商户分布允许拆分 | 慢查询仍未修复，或一个大商户已超过单分片容量 |

分区仍由一台主库承接写入。若压力来自写吞吐，历史清理一直稳定，可从第一阶段直接进入 Vitess 评估。不要用固定总行数决定切换时机。

## 0. 先确定数据边界

| 表 | 现有访问与风险 | 演进目标 |
| --- | --- | --- |
| `payment_order` | 商户、应用、订单号或交易号点查；商户时间范围列表；按 ID 改状态 | 原单唯一，创建时间不可变，所有写入可定位到商户 |
| `payment_order_product` | GORM 仅按 `order_no` 预加载，跨商户同号有串单风险 | 改成商户、应用、订单号联合关联，随主单同分片 |
| `refund_order` | 按退款号、退款交易号查询；按原单汇总可退金额 | 退款独立幂等，按原支付商户归属，支持多次部分退款 |
| `refund_order_product` | 当前模型只有订单号和退款号等字段，没有商户与应用字段 | 先补归属再分片，多义记录进入人工核对队列 |
| `payment_request_log` | 按创建时间清理，含请求和响应 | 先做分区试点，日志脱敏，独立保留期 |
| `payment_expire_record` | 按过期时间扫描，现有 ID 游标与时间排序不一致 | 使用过期时间和 ID 双列游标 |
| `notify_record` | 支付和退款延迟推送、逾期补偿、按 ID 领取 | 保留领取条件和尝试次数，分片后按商户领取 |

主要代码入口为 [支付仓储](../server/plugin/payment/infrastructure/persistence/payment_order.go)、[支付领域逻辑](../server/plugin/payment/domain/payment.go)、[退款仓储](../server/plugin/payment/infrastructure/persistence/refund.go)、[通知仓储](../server/plugin/payment/infrastructure/persistence/notify.go)、[补偿任务](../server/plugin/payment/cron/cron.go) 和 [插件启动迁移](../server/plugin/plugin.go)。生成模型中的 `orderNoIndex` 等标记不能代替实际索引清单。用版本化 SQL 管理上线变更，先演练安装、升级和重启，避免 AutoMigrate 改回主键或重建约束。

### 基线与上线门槛

1. DBA 在生产只读副本或脱敏快照采集下列结果，保存七张表的 `SHOW CREATE TABLE`，记录列类型、排序规则、空值、外键、触发器和已有分区。统计大商户流量、最大单商户存储量和日增量。
2. 后端按下单、查单、列表、回调、退款、通知领取分别记录至少一个完整峰谷周期的 QPS、P95/P99、扫描行、锁等待、死锁、复制延迟和队列最老消息年龄。分别测 Redis 命中和绕过缓存的回源路径。
3. 在隔离库用相同数据分布回放日常峰值和两倍峰值。建议门槛为点查扫描行接近返回行、P99 不超过既有服务目标且相对基线退化不超过 10%、复制延迟不超既定预算。任一跨商户读写、重复扣款、丢单或金额差异直接阻断上线。
4. 每次结构切换前完成全备与 binlog 定点恢复演练，记录恢复耗时、所需磁盘、负责人和停止条件。备份恢复不能代替对切换后新增写入的追平。

```sql
SELECT VERSION(), @@time_zone, @@system_time_zone, @@binlog_format;
SELECT table_name, index_name, non_unique,
       GROUP_CONCAT(column_name ORDER BY seq_in_index) AS cols
FROM information_schema.statistics
WHERE table_schema = DATABASE() AND table_name IN
 ('payment_order','payment_order_product','refund_order','refund_order_product',
  'payment_request_log','payment_expire_record','notify_record')
GROUP BY table_name,index_name,non_unique;

-- 以下检查可能全表扫描，在快照上运行。输出只供授权人员核对。
SELECT COUNT(*) AS invalid_keys FROM payment_order
WHERE COALESCE(TRIM(mch_no),'')='' OR COALESCE(TRIM(app_no),'')=''
   OR COALESCE(TRIM(order_no),'')='' OR created_at IS NULL;
SELECT mch_no,app_no,order_no,COUNT(*) AS n FROM payment_order
GROUP BY mch_no,app_no,order_no HAVING COUNT(*)>1 LIMIT 100;
SELECT mch_no,app_no,trade_no,COUNT(*) AS n FROM payment_order
WHERE trade_no IS NOT NULL AND trade_no<>''
GROUP BY mch_no,app_no,trade_no HAVING COUNT(*)>1 LIMIT 100;
```

## 1. MySQL 单表加索引

### 1.1 先修正订单写入边界

[支付流程](../server/plugin/payment/domain/payment.go) 会复用允许重试的订单，现有新单保存放在渠道调用后的 defer 中。只加唯一索引仍可能出现两次渠道请求。建议按以下顺序改造。

1. 确认业务契约，默认一组 `(mch_no, app_no, order_no)` 对应一张主单。核实渠道切换是否需要独立尝试记录，需要时拆出尝试表。明确大小写、空白、最长字段及排序规则。商户取自已授权上下文，不能只信请求体。
2. 重复历史单按支付渠道流水、退款和对账结果逐笔归属。保留原始记录和映射，禁止简单保留最大 ID。若产品允许一号多单，先定义版本或尝试号，暂用普通索引。
3. 发布兼容唯一键冲突的代码，先在短事务写入待支付主单和明细，提交后才调用渠道。重复请求读取原单并核对金额、币种等不可变参数；处理中返回已有状态，未知结果先向渠道查单。使用稳定的渠道幂等号，禁止在数据库事务中等待外部 HTTP。
4. 在受控写入窗口完成最终查重、键列非空约束和唯一索引，再启用原子占单。重复键错误按实际冲突键处理。状态更新带商户、应用、ID 和旧状态，检查 `RowsAffected`，未命中先重读，禁止用 GORM `Save` 在未命中时回退插入。
5. 把状态变更及待发事件写入同一事务的 outbox，提交后由投递器发送，确认后标记。使用稳定事件 ID 去重，覆盖事务提交后进程崩溃和消息重复投递。缓存失效覆盖订单号、交易号及组合键。此项为建议新增能力。

### 1.2 分批创建候选索引

下列 DDL 按本机字段名编写。先比对已有索引的最左前缀，逐表逐批执行；生产先设短的元数据锁等待超时，监控磁盘、写延迟及副本。若实例拒绝 `LOCK=NONE`，停止并重新排期。普通索引可先用不可见索引在测试会话验证。唯一索引即使不可见也会执行唯一性检查。

```sql
SET SESSION lock_wait_timeout=5;
-- 先做高频查单和商户列表
ALTER TABLE payment_order
  ADD INDEX ix_po_trade (mch_no,app_no,trade_no),
  ADD INDEX ix_po_list (mch_no,created_at,id),
  ALGORITHM=INPLACE, LOCK=NONE;

-- 仅适用于已满足 1.1 的一号一单模型；否则先建同列普通索引
ALTER TABLE payment_order
  ADD UNIQUE INDEX uk_po_order (mch_no,app_no,order_no),
  ALGORITHM=INPLACE, LOCK=NONE;

-- 明细查询须同步改写联合条件
ALTER TABLE payment_order_product
  ADD INDEX ix_pop_order (mch_no,app_no,order_no),
  ALGORITHM=INPLACE, LOCK=NONE;
ALTER TABLE refund_order
  ADD INDEX ix_ro_order (mch_no,app_no,order_no,status),
  ADD INDEX ix_ro_refund (mch_no,app_no,refund_no),
  ADD INDEX ix_ro_trade (mch_no,app_no,refund_trade_no),
  ALGORITHM=INPLACE, LOCK=NONE;
ALTER TABLE payment_request_log ADD INDEX ix_prl_age (created_at,id),
  ALGORITHM=INPLACE, LOCK=NONE;
ALTER TABLE payment_expire_record ADD INDEX ix_per_due (expire_time,id),
  ALGORITHM=INPLACE, LOCK=NONE;
ALTER TABLE notify_record
  ADD INDEX ix_nr_due (notify_type,notify_status,last_notify_time,id),
  ADD INDEX ix_nr_order (mch_no,app_no,notify_type,out_no),
  ALGORITHM=INPLACE, LOCK=NONE;
```

退款号的唯一性也需独立查重后再决定。支付交易号可能在创建初期为空，先保留普通索引。应用筛选或状态筛选确实占主要负载时，再分别评估 `(mch_no,app_no,created_at,id)`、`(mch_no,status,created_at,id)`，避免为所有组合建索引。

### 1.3 查询与验收

当前列表按 `id DESC` 加 OFFSET，时间索引不能直接保证跨时间的 ID 排序。产品确认允许按创建时间排序后改为下列参数化查询。首屏省略游标条件；下一页用上一页末行的时间和 ID。若必须保持原顺序，单独评估 `(mch_no,id)` 加时间过滤。旧接口的闭区间结束时间须在入口统一换算，禁止静默漏掉边界记录。

```sql
SELECT id,order_no,trade_no,status,payment_amount,currency,created_at
FROM payment_order
WHERE mch_no=? AND created_at>=? AND created_at<?
  AND (created_at<? OR (created_at=? AND id<?))
ORDER BY created_at DESC,id DESC LIMIT 51;
```

- `GetModel` 和 `GetOrderWithCache` 分别验证订单号、交易号和两者同时传入。明细加载加入商户、应用条件。退款总额校验与退款占额在同一商户事务内串行，测试并发部分退款。
- 过期扫描按 `(expire_time,id)` 升序翻页；通知补偿改用 `(last_notify_time,id)` 升序，游标条件与排序一致。固定批次上界，重复领取仍按通知状态、次数和租约防重。仅添加索引不会修复原有游标问题。
- 对高频查询在快照执行 `EXPLAIN ANALYZE`，保存实际行数、耗时和排序。对比大商户、小商户、无结果、跨月、深页和同秒多单。监控新增索引后的写放大。手机号、订单明细和渠道报文不得进入压测报告。
- **回退**：先用开关恢复原查询，对普通索引执行如 `ALTER TABLE payment_order ALTER INDEX ix_po_list INVISIBLE`，观察后再删除。已依赖唯一键占单的版本不得直接删唯一索引，先切回兼容代码并暂停并发新单。

## 2. MySQL 按月分区

### 2.1 先试日志，再评估主单

MySQL 要求每个唯一键都包含分区列，包括主键；分区 InnoDB 表与外键约束不兼容。参见 [唯一键限制](https://dev.mysql.com/doc/refman/8.0/en/partitioning-limitations-partitioning-keys-unique-keys.html) 和 [存储引擎限制](https://dev.mysql.com/doc/refman/8.0/en/partitioning-limitations-storage-engines.html)。在源表和引用源表的其他表上都要检查外键。没有明确收益的关联表继续单表。

先选 `payment_request_log` 演练。若维持现有按天清理要求，采用日分区或保留尾部逐行清理，不能用整月删除替代较短保留期。统一应用、MySQL 会话和任务的时间语义，确认 `created_at` 采用同一时区，禁止更新分区时间。支付回调、退款和过期时间都不能替代原单创建时间。

### 2.2 用独立定位表保障跨月唯一

直接把主单唯一键扩为 `(mch_no,app_no,order_no,created_at)` 会允许同一业务号在不同时间重复写入。先建立**不按时间分区**的定位表，承接原唯一约束。示例假定交易号在商户和应用内唯一，若不成立先明确额外查找条件。字符集和排序规则须与原表及业务等值规则一致。

```sql
CREATE TABLE payment_order_locator (
  id BIGINT NOT NULL AUTO_INCREMENT,
  mch_no VARCHAR(100) NOT NULL,
  app_no VARCHAR(100) NOT NULL,
  order_no VARCHAR(64) NOT NULL,
  trade_no VARCHAR(100) NULL,
  created_at DATETIME NOT NULL,
  PRIMARY KEY(id),
  UNIQUE KEY uk_loc_order(mch_no,app_no,order_no),
  UNIQUE KEY uk_loc_trade(mch_no,app_no,trade_no)
) ENGINE=InnoDB;
```

1. 历史行显式保留原 ID 和原始创建时间，空交易号转为 NULL。新写入统一由定位表分配 ID，分区主表显式写入同一 ID、时间，GORM 关闭主表自动分配。切换发号前追平定位表、暂停写入并核对下一 ID 高于历史最大值，禁止双发号源。
2. 新单同事务写定位表、主单、商品和待发事件。交易号补写或变更也在同一事务内完成。定位表唯一冲突时返回原单，失败整体回滚。
3. 查单或回调先按商户、应用和单号查定位表，再用 `mch_no + app_no + id + created_at` 精确查询；状态和通知更新同样携带这些条件。缓存只作加速，未命中回查定位表。旧消息只有 ID 时先解析可信归属，迁入 Vitess 前消除该路径。
4. 定位表至少覆盖幂等、防重、退款、争议和历史查询的最长有效期。归档后保留定位或墓碑，明确返回归档状态，不能把已归档单当作新单。

### 2.3 在空影子表演练

以下示例假设第一阶段已建立 `uk_po_order` 且没有其他独立唯一键。先核对 `SHOW CREATE TABLE`，保留原列精度、注释和必要默认值。示例只展示边界，正式执行前按存量最早月份至未来至少两个月生成完整分区。

```sql
CREATE TABLE payment_order_next LIKE payment_order;
ALTER TABLE payment_order_next
  DROP INDEX uk_po_order, DROP PRIMARY KEY,
  MODIFY id BIGINT NOT NULL,
  MODIFY created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  ADD PRIMARY KEY(id,created_at),
  ADD INDEX ix_po_order(mch_no,app_no,order_no);
ALTER TABLE payment_order_next PARTITION BY RANGE COLUMNS(created_at) (
  PARTITION p_before VALUES LESS THAN ('2026-12-01'),
  PARTITION p202612 VALUES LESS THAN ('2027-01-01'),
  PARTITION p202701 VALUES LESS THAN ('2027-02-01'),
  PARTITION pmax VALUES LESS THAN (MAXVALUE)
);
ALTER TABLE payment_order_next REORGANIZE PARTITION pmax INTO (
  PARTITION p202702 VALUES LESS THAN ('2027-03-01'),
  PARTITION pmax VALUES LESS THAN (MAXVALUE)
);
EXPLAIN SELECT id FROM payment_order_next
WHERE mch_no='demo' AND created_at>='2027-01-01' AND created_at<'2027-02-01';
```

检查执行计划的 `partitions` 只包含 `p202701`。定时检查未来空分区和 `pmax` 是否有数据，提前告警。明细若跟随分区，新增原单创建时间并回填，不能用明细自己的入库时间猜分区。

### 2.4 迁移、切换与回退

1. 先上线兼容新旧结构的读写代码，冻结自动 DDL。以一致性快照和对应 binlog 位点为起点保留增量；按 ID 分段回填定位表和影子表，保留原值和检查点，按复制延迟限速。全量完成后按事务顺序回放增删改，防止旧快照覆盖新状态。
2. 逐商户、应用、日期、币种、状态对账，验证原单与定位表一一对应。影子读只比较结果，不调用渠道、不发消息。回放月末下单、次月回调、跨月部分退款、晚到通知和重复消息。
3. 切换窗口暂停下单、回调写入、消费者和定时任务；入口要能可靠缓冲或要求上游重试，不能在未持久化前确认成功。追平最终位点，确认无长事务，核对发号和差异后在同库用一次 `RENAME TABLE` 交换新旧表名。启用新路由，更新缓存版本，先放小流量再恢复全部任务。
4. **回退**：尚未恢复写入时可原子换回。恢复写入前必须准备反向增量或可重放的变更日志。恢复写入后先停写，回放新增和更新到旧结构，核对旧表自增水位及金额，再换回。无法证明追平时保持写保护，禁止直接换回旧表。
5. 删除旧分区前完成归档校验及恢复演练，确认无待处理退款、通知、争议或留存要求。删除分区会删除对应数据，需独立审批，不能与迁移脚本捆绑执行。

## 3. Vitess 按商户水平分片

### 3.1 路由与表边界

以 `mch_no` 为候选主 Vindex，使用字符串映射。先用真实商户分布模拟各分片容量和写入峰值。要求商户号规范化、非空且不可变，避免数据库判等和路由判等不一致。单一大商户无法靠增加商户分片摊薄，需另评估应用级拆分或独立部署。

| 位置 | 表和职责 |
| --- | --- |
| `payments` 分片 keyspace | 主单、定位表、两类商品、退款、通知、过期记录、请求日志以及业务 outbox 和事件去重记录，按相同商户路由 |
| 非分片管理库 | 用户、角色、菜单、权限、平台配置；商户及应用目录负责授权和路由解析 |
| 汇总读模型 | 跨商户大盘、对账和导出，通过事件或 CDC 维护；按商户和业务日校验，不在在线请求中全分片聚合 |

以下为 VSchema 片段。上线前补齐所有迁移表，逐一确认已有可用的 `mch_no` 字段。退款商品、事件处理记录等缺失归属时，先加可空列、双写、按可信父记录回填、隔离歧义，再加非空约束。不能仅凭订单号回填。

```json
{
  "sharded": true,
  "vindexes": {"by_merchant": {"type": "unicode_loose_md5"}},
  "tables": {
    "payment_order": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]},
    "payment_order_locator": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]},
    "payment_order_product": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]},
    "refund_order": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]},
    "refund_order_product": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]},
    "notify_record": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]},
    "payment_expire_record": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]},
    "payment_request_log": {"column_vindexes": [{"column":"mch_no","name":"by_merchant"}]}
  }
}
```

Vindex 决定分片位置，分片内部仍需第一阶段的本地索引。详见 [Vitess Vindexes](https://vitess.io/docs/23.0/reference/features/vindexes/)。

- 所有在线订单 SQL 必带可信 `mch_no` 等值条件。回调只有应用号时先从目录解析商户并验签；无法唯一定位时拒绝或隔离。权限校验仍由服务层负责。
- 改造 `ConfirmNotifyStatus`、`UpdateStatus`、明细预加载、退款、通知和过期清理，消除只传 ID 的写入。消息体带商户、应用、业务号和事件 ID，保留旧消息兼容期。RabbitMQ 与 RocketMQ 消费遵循同一规则。
- 使用非分片 Vitess Sequence 或应用统一发号，切换初值高于历史高水位。支付 ID 仅由定位表或统一发号器生成一次。其余仍需全局唯一的自增 ID 也要逐表迁移。不得依赖不同分片各自的自增值全局唯一。
- 支付、退款占额、定位、待投递事件保持同一分片短事务。平台级任务按商户分批调度，按分片独立保存游标，避免每个 Worker 重复全库扫描。分区若仍有归档收益可在分片内保留，统一调度各分片 DDL。

### 3.2 分两次切换

下面以 Vitess 23 文档为参考，实施前在目标版本确认 CLI 参数、备份恢复、拓扑及复制兼容性。普通 MySQL 不能直接作为已存在的 Vitess keyspace 使用。

1. **准备集群**。部署拓扑服务、VTGate、VTTablet 和控制面，准备主副本、备份、故障切换和监控。先用隔离环境对 GORM、预编译语句、事务、时区、排序规则及分区 DDL 做兼容回放。目标 keyspace 由迁移工具管理结构，关闭应用自动建表。
2. **接入存量库**。将源 MySQL 通过受支持的外部导入流程复制到未分片 keyspace，或完成受控接管。核验 GTID、ROW binlog、完整行镜像、保留窗口及复制权限。先验证 VTGate 单分片读写，旧入口切只读，杜绝双主。
3. **迁移业务表**。从已接入的源 keyspace 用 [MoveTables](https://vitess.io/docs/23.0/reference/vreplication/movetables/) 迁至启用上述 VSchema、初始仅一个全范围分片的 `payments`。一起迁移同事务表，管理表不动。确认复制健康，完成 [VDiff](https://vitess.io/docs/23.0/reference/vreplication/vdiff/) 和业务对账，先切只读流量后切主写。确认反向复制可用，观察期结束后再完成工作流。
4. **水平拆分**。使用 [Reshard](https://vitess.io/docs/23.0/reference/vreplication/reshard/) 将全范围分片 `-` 拆成 `-80`、`80-`。按容量决定是否继续拆分。创建目标副本、检查结构与复制、限速全量、追增量、运行 VDiff，再按只读副本、主写顺序执行 SwitchTraffic。两次迁移分开审批和验收。
5. **验证与回退**。用 VTGate 的 `VEXPLAIN PLAN` 验证点查、退款和状态变更为单分片，跟踪 scatter 次数、分片负载偏斜、复制延迟、连接池和队列积压。切换前可取消尚未切流的工作流。切写后先确认反向复制已追平，再按工作流执行 ReverseTraffic；涉及切回独立 MySQL 时还需单独准备反向同步。未过观察期不得执行 Complete 或删除源表。

## 4. 每次切换的验收单

在同一业务截止位点对源、目标分别执行下列模板，按键比较结果；大表拆成小时或天。按币种分开，保持原始整数金额单位。行数和总额相符后仍要检查逐单差异。

```sql
SELECT mch_no,app_no,DATE(created_at) AS biz_day,currency,status,
       COUNT(*) AS orders,SUM(order_amount) AS ordered,SUM(payment_amount) AS paid_field
FROM payment_order
WHERE mch_no=? AND created_at>=? AND created_at<?
GROUP BY mch_no,app_no,DATE(created_at),currency,status;
```

`paid_field` 只是字段校验和。实收另按业务成功状态、渠道流水及退款明细核对，不能把所有状态的金额直接当作收入。

| 负责人 | 上线前必须提供 | 立即停止放量的信号 |
| --- | --- | --- |
| 后端 | 同号并发、跨商户同号、重试、跨月回调、乱序事件、部分退款、冷热缓存测试 | 重复渠道请求、状态回退、越权或超额退款 |
| DBA | 结构差异、执行计划、空间预算、快照位点、增量追平、回滚演练及恢复耗时 | 数据差异、长时间阻塞、复制落后超预算 |
| 测试与对账 | 按商户、日期、币种核对主单、明细、退款、通知和渠道账单；检查孤儿记录 | 业务键缺失或重复、任何未解释金额差异 |
| 运维 | 先内部商户，再小流量、分批全量；记录版本、开关、指标及每次切换时间 | 延迟或错误率持续超标、队列堆积、单分片过热 |

第一批交付建议拆成三个独立变更：查询与索引、幂等与状态更新、任务游标与关联隔离。完成基线复测后再决定是否启动分区试点。业务灰度可按商户控制，物理 DDL 和 Vitess 切流的实际范围须单独确认。
