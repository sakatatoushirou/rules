# 代理规则订阅

`main` 存放 Go 生成器，订阅文件位于 [release](https://github.com/sakatatoushirou/rules/tree/release) 分支。已有订阅 URL 保持不变。

| 客户端 | 目录 | 域名列表 | IPv6 |
|---|---|---|---|
| Clash | [clash](https://github.com/sakatatoushirou/rules/tree/release/clash) | YAML，`behavior: domain` | `behavior: ipcidr` |
| Loon | [loon](https://github.com/sakatatoushirou/rules/tree/release/loon) | `DOMAIN`、`DOMAIN-SUFFIX` | `IP-CIDR6` |
| Quantumult X | [qx](https://github.com/sakatatoushirou/rules/tree/release/qx) | `host`、`host-suffix` | `ip6-cidr` |
| Surge | [surge](https://github.com/sakatatoushirou/rules/tree/release/surge) | DOMAIN-SET，前导点表示后缀 | RULE-SET，`IP-CIDR6` |

订阅时使用原始文件地址，例如 [Loon 中国 IPv6](https://raw.githubusercontent.com/sakatatoushirou/rules/release/loon/cn6-ips.txt)。对应客户端的其他列表沿用相同路径格式。

## 国内外分流

对于按顺序匹配的客户端，建议按下表排列。先匹配例外，再匹配范围较大的规则。已有配置如果只订阅两个主列表，需要加入例外列表才能处理全部父子域名冲突。

| 顺序 | 文件 | 策略 |
|---|---|---|
| 1 | `geolocation-!cn@cn.txt` | 直连 |
| 2 | `cn@!cn.txt` | 代理 |
| 3 | `cn.txt` | 直连 |
| 4 | `geolocation-!cn.txt` | 代理 |

例如上游 [tencent](https://github.com/v2fly/domain-list-community/blob/master/data/tencent) 中的 `full:wetv.qq.com @!cn` 只匹配这个主机。Loon 的 `cn@!cn.txt` 会包含 `DOMAIN,wetv.qq.com`，`cn.txt` 保留 `DOMAIN-SUFFIX,qq.com`，因此 `www.qq.com` 仍可直连。单独的后缀规则无法排除其中一个子域名。

## 转换行为

- 遵循 [V2Fly 数据语法](https://github.com/v2fly/domain-list-community#structure-of-data)。裸域名和 `domain:` 匹配域名及其子域名，`full:` 只匹配当前主机。先执行多层 include 和标签筛选，再按列表去重。
- `include:apple @ads` 只选含 `@ads` 的条目。`@!cn` 是标签，`@-!cn` 表示排除带该标签的条目。
- 为兼容旧订阅，部分地区标签文件会从被排除的条目和上游 `category-cn-expat` 重建。旧广告列表的 `@cn` 兼容文件只保留与筛选后广告域名重叠的规则。
- 区域标签优先于未标记的条目。同一规则同时出现在两个主列表且没有地区标记时，优先直连。两个例外列表也会收录需要提前匹配的具体域名。
- Loon 和 Quantumult X 支持输出 `keyword:`。Clash 域名列表和 Surge DOMAIN-SET 仅保留域名。当前四种订阅格式均不将 `regexp:` 改写为 URL 正则。构建日志统计无法表示的规则，包含嵌套引用产生的重复次数。
- 自定义条目位于 [custom](custom)，按同名文件与上游合并。IP、公共 DNS 和数据库的来源见 [source.go](internal/source/source.go)。

## 构建与发布

需要 Go 1.24 或更高版本。以下命令在仓库根目录执行，完整构建需要联网，输出目录须事先不存在。

```sh
git clone --depth 1 https://github.com/v2fly/domain-list-community.git
git clone --depth 1 --branch release https://github.com/sakatatoushirou/rules.git previous
go test ./...
go vet ./...
go run . -data domain-list-community/data -custom custom -previous previous -out release
```

[Build](.github/workflows/cron.yml) 每日 UTC 00:00（北京时间 08:00）计划运行，也可通过 main 分支推送或手动触发。构建先写入临时目录，再与上次发布逐个核对。已有路径丢失、关键列表异常缩小、出现明显整站误拦或数据校验失败时，停止发布并保留上一版。生成结果未变时跳过提交。正常发布使用快进推送，提交信息记录生成器和上游数据的版本。
