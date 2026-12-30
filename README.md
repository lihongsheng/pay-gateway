数据库设计与上线指南见 [支付单存储演进与实施手册](docs/payment-order-storage.md)。

### 本机 Docker 部署

Windows x64 上准备 Docker Desktop（Linux 容器），在项目根目录运行 `./deploy-local.ps1`。前端入口为 [本机支付后台](http://127.0.0.1:8081/install)，[Swagger](http://127.0.0.1:8081/swagger/index.html) 提供后台接口文档。

首次安装选择 MySQL，主机填写 `mysql`，端口 `3306`，数据库 `go_payment_admin`，用户名 `gateway`。密码读取本机 `docker-compose.yml` 中的 `MYSQL_PASSWORD`。测试连接成功后进入「服务配置」，再手动创建管理员。仅 Web 映射到本机回环端口。此配置用于本机调试，未配置实际支付渠道。

在「服务配置」中填写以下信息。

- 后端域名用于生成支付和退款回调地址。仅在本机调试时可保留当前站点地址。接入真实渠道时请填写外网可访问的 HTTPS 地址，按需包含反向代理前缀。
- 本机 Compose 使用 `redis:6379`、数据库编号 `0`，默认密码留空。使用外部 Redis 时填写从后端容器可访问的地址。
- RabbitMQ 默认沿用 Compose 的连接信息。选择手动配置时填写主机和端口、虚拟主机、用户名和原始密码，按需开启 TLS。提交安装时会先连接 Redis 和已配置的消息队列，连接失败可返回修改。
- 手填凭据会保存在服务端配置文件中，请限制该文件访问权限。现有安装不会自动重新进入向导。

再次运行脚本会更新前后端。首次运行从 `docker-compose.example.yml` 生成本机 `docker-compose.yml`，优先迁移旧版 MySQL 凭据。请保留该文件与 `.deploy-local/config/`，不要提交真实密码。已有数据卷的密码不会随 YAML 修改而自动更新。MySQL 和上传文件存放在独立的 Docker 卷中。可使用 `docker compose stop` 停止服务。

### 选择消息队列

支付插件通过 `queue.Publisher` 发布即时或延迟事件。服务启动时由 `queue.Open` 创建一个驱动，数据库和插件就绪后才启动消费者。安装向导手动指定 RabbitMQ 后，服务重启也优先使用该连接。如需恢复环境变量控制，请将配置中的 `rabbitmq.explicit` 设为 `false` 并重启。其余情况下配置优先级为环境变量 `QUEUE_DRIVER`、服务端 `queue.driver`、已有 RabbitMQ 连接配置。可选值为 `rabbitmq` 和 `rocketmq`。默认 Compose 使用 RabbitMQ。

切换前暂停新请求，将旧队列中的待消费、未确认、延迟和失败消息处理完毕。两个驱动不会自动迁移消息，切换时不要删除旧数据卷。重建后端后需刷新 Web 反向代理。

#### RocketMQ 5

首次部署先运行 `./deploy-local.ps1` 生成本地配置。已有配置可直接使用以下命令，需要支持 `!override` 的 Docker Compose。

```powershell
docker compose -f docker-compose.yml -f compose.rocketmq.yaml up -d --build
docker compose -f docker-compose.yml -f compose.rocketmq.yaml restart web
```

覆盖文件启用 NameServer、Broker 和一次性初始化任务，沿用原数据库和 Redis。Broker 通过时间轮投递延迟消息，使用独立卷 `rocketmq_store`。切换后旧 RabbitMQ 容器可在确认排空后用 `docker compose stop rabbitmq` 停止。恢复默认驱动使用 `docker compose up -d --build` 和 `docker compose restart web`。

连接外部 RocketMQ 时配置 `queue.driver: rocketmq` 和 `rocketmq.nameservers` 地址列表，也可设置 `QUEUE_DRIVER=rocketmq` 和 `ROCKETMQ_NAMESERVERS=host1:9876,host2:9876`。启用 ACL 时同时设置 `ROCKETMQ_ACCESS_KEY` 和 `ROCKETMQ_SECRET_KEY`。使用开启时间轮的 RocketMQ 5 Broker，确保后端可访问 Broker 注册的地址。

本机初始化任务创建 7 个主题。自定义环境需按 `gateway_<env>_<topic>` 预建主题，名称中的点转成下划线，例如 `gateway_local_payment_status`。每个消费组名由物理主题名和业务组名以下划线连接。处理失败交给 RocketMQ 重投，超过上限后检查对应的 `%DLQ%` 死信主题。

#### RabbitMQ 消息与延迟通知

Compose 内的后端通过 `rabbitmq:5672` 连接消息服务。用户名和密码由 YAML 中的 `RABBITMQ_DEFAULT_USER`、`RABBITMQ_DEFAULT_PASS` 定义，通过别名传给后端。消息持久化到 `rabbitmq_data`，无需向宿主机暴露端口。非 Compose 部署在服务端配置 `rabbitmq.url`，例如 `amqp://user:password@host:5672/`。未配置时不启动消费者，发布操作返回错误。

支付与退款通知首次立即发送。失败后分别延迟 10、15、20、25 秒，含首次共最多 5 次。每种间隔使用独立的 TTL 队列，过期后由死信交换机路由到重试队列，无需安装插件。每 2 分钟扫描一次最近 24 小时内逾期超过 2 分钟的待通知记录，用于补偿投递中断。消费前按通知记录、类型和尝试次数领取任务。商户端仍需按业务单号幂等处理重复通知。

使用 `docker compose exec rabbitmq rabbitmqctl list_queues name consumers messages` 查看队列。消费处理报错会重新投递一次，仍失败的消息进入对应的 `.failed` 队列，需排查后再处理。`.failed` 和延迟队列没有常驻消费者。

升级旧版时先备份数据库，再同时更新前后端。启动时会迁移菜单规则和 Casbin 接口路径。后台鉴权接口统一使用 `/private/v1/`，对外支付接口保留 `/public/v1/`。详见 [开发规范](AGENTS.md) 和 [界面规范](docs/UI.md)。

### 项目介绍
   本系统支持多商户多应用的聚合支付系统。在支付渠道支持微信、支付宝、富友支付等。支付渠道动态配置，新增支付渠道只需按照规范设置对应配置即可。
### 项目特点
1. 聚合支付系统，基于多商户多应用的聚合支付系统。
2. 适配多支付渠道，新增支付渠道按照 sdk 规范适配即可。
3. 支持单应用配置多微信账户支付。
4. 支付失败，收银台自动轮询重试支付。
5. 在应用支持多微信账户应用,开启路由模式，自动屏蔽微信限制支付，限制获取用户openid的微信账户

### 业务流程

#### 聚合码支付
##### 非支持多微信账户应用
```mermaid
sequenceDiagram
actor User
participant PayPage as 支付H5页面（二维码）
participant PaySys as 支付系统
participant WxPay as 微信/支付宝..支付渠道

    %% 1. 生成聚合二维码
    Note over PaySys: 1. 生成聚合二维码
    PaySys->>PayPage: 生成聚合二维码

    %% 2. 用户扫码
    User->>PayPage: 2. 微信扫码打开页面
    PayPage->>PayPage: 加载页面基础信息


    %% 3. 用户输入金额
    User->>PayPage: 3. 输入金额，点击支付（携带UA等信息）

    %% 4. 支付系统处理
    PayPage->>PaySys: 4. 提交支付请求
    Note over PaySys: 5. 调用微信等支付接口
    PaySys->>WxPay: 5. 调用统一下单
    WxPay->>PaySys: 返回prepay_id等参数
    Note over PaySys: 6. 记录支付单&日志
    PaySys->>PayPage: 7. 返回微信支付参数

    %% 8. 唤起支付
    PayPage->>WxPay: 8. 唤起微信支付
    User->>WxPay: 9. 用户输入密码/确认支付

    %% 10. 支付成功回调
    WxPay->>PaySys: 10. 异步回调支付成功
    Note over PaySys: 11. 验签、更新订单状态

    %% 11. 页面跳转成功
    PayPage->>PaySys: 监听支付结果
    PayPage->>User: 12. 跳转到支付成功页
```
##### 支持多微信账户应用
```mermaid
sequenceDiagram
    actor User
    participant PayPage as 支付H5页面（二维码）
    participant PaySys as 支付系统
    participant WxPay as 微信/支付宝..支付渠道

    %% 1. 生成聚合二维码
    Note over PaySys: 1. 生成聚合二维码
    PaySys->>PayPage: 生成聚合二维码

    %% 2. 用户扫码
    User->>PayPage: 2. 微信扫码打开页面
    PayPage->>PayPage: 加载页面基础信息


    %% 3. 用户输入金额
    User->>PayPage: 3. 输入金额，点击支付（携带UA等信息）

    %% 4. 支付系统处理
    PayPage->>PaySys: 4. 提交支付请求
    Note over PaySys: 5. 调用微信等支付接口
    PaySys->>WxPay: 5. 调用统一下单
    WxPay->>PaySys: 返回支付失败
    Note over PaySys: 6. 记录支付单&日志
    PaySys->>PaySys: 7. 判断是否可以重试
    PaySys->>PayPage: 9. 返回支付结果

    %% 8. 支付重试
    PayPage->>PayPage: 9.1 判断是否是可以重试错误，是刷新页面获取另一个微信账户
    PayPage->>PayPage: 9.2 判断是否刷新后的重试，自动唤起支付。

    Note over PaySys: 10. 调用微信等支付接口
    PaySys->>WxPay: 11. 调用统一下单
    WxPay->>PaySys: 返回prepay_id等参数
    Note over PaySys: 12. 记录支付单&日志
    PaySys->>PayPage: 13. 返回微信支付参数

    %% 11. 页面跳转成功
    PayPage->>PaySys: 监听支付结果
    PayPage->>User: 12. 跳转到支付成功页
```
#### 收银台支付
##### 非多微信账户应用
```mermaid
sequenceDiagram
    actor User
    participant mch as     商户系统
    participant PayPage as 支付收银台页面
    participant PaySys as  支付系统
    participant WxPay as   微信/支付宝..支付渠道

    %% 1. 生成支付单
    Note over mch: 1. 生成订单
    mch->>PaySys:  2. 创建支付单
    Note over PaySys: 记录支付单信息
    PaySys->>mch:  返回支付单信息以及收银台页面


    %% 2. 引导用户支付
    mch->>User: 3. 引导用户打卡收银台页面
    User->>PayPage: 加载收银台页面


    %% 3. 加载订单信息
    PayPage->>PaySys: 4. 加载订单标题及金额等信息
    PayPage->>PayPage: 渲染页面
    %% 4. 支付
    User->>PayPage: 5. 提交支付请求
    PayPage->>PaySys: 6. 接受请求
    Note over PaySys: 10. 调用微信等支付接口
    PaySys->>WxPay: 11. 调用统一下单
    WxPay->>PaySys: 返回prepay_id等参数
    Note over PaySys: 12. 更新支付单&日志
    PaySys->>PayPage: 13. 返回微信支付参数

    %% 11. 页面跳转成功
    PayPage->>PaySys: 监听支付结果
    PayPage->>User: 12. 跳转到支付成功页
```
##### 多微信账户应用
重试流程和聚合码支付一致
#### 接口支付
接口支付对于多微信账户应用，需要先获取微信账户信息，再进行支付。因此商户系统在调用支付接口的时候需要传递在支付系统中支付渠道的编码以及商户系统获取到的openid。如果不是多微信账户应用，则不需要传递支付渠道的编码。
```mermaid
sequenceDiagram
    actor User
    participant mch as     商户系统
    participant PayPage as 支付收银台页面
    participant PaySys as  支付系统
    participant WxPay as   微信/支付宝..支付渠道

    %% 1. 生成支付单
    User->>mch: 1. 生成订单
     User->>mch: 2. 发起支付
    mch->>PaySys:  2. 调用支付
    PaySys->>PaySys: 接受请求，记录支付单&日志
    PaySys->>WxPay: 3. 调用统一下单
    WxPay->>PaySys: 返回prepay_id等参数
    Note over PaySys: 6. 更新支付单&日志
    PaySys->>mch: 7. 返回微信支付参数
    mch->>mch: 监听支付结果
    mch->>User: 12. 跳转到支付成功页
```
### 功能模块
1. 商户管理
   1. 商户信息管理
   2. 商户状态管理
   3. 商户用户管理
2. 应用管理
   1. 应用信息管理
   2. 应用聚合二维码生成
   3. 应用下支付配置
3. 支付
   1. 支付列表
   2. 支付详情
   3. 支付退款
   4. 支付超时关闭
   5. 支付退款发起
4. 支付路由
   1. 路由条件 监听到获取用户openid受到微信限制
   2. 路由条件 监听到支付受到微信限制（如达到最大收款次数）
   3. 路由条件 应用支付账户配置的日最大收款次数
5. 退款
   1. 退款列表
   2. 退款详情
6. 数据看板
7. 菜单管理等

### 模块截图
#### 商户管理
![商户管理](/docs/img/mch.png)
#### 应用管理
![应用列表](/docs/img/application_list.png)
![应用编辑](/docs/img/application_edit.png)
![支付通道列表](/docs/img/channel_list.png)
#### 数据看板
![dashboard](/docs/img/dashboard.png)
