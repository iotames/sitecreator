# Jianye Textiles 公开参考网站初步审计

**审计日期**：2026-12-22
**参考网站**：https://jianyetextiles.com/
**状态**：初步公开页面审计；不是完整 Crawl，也不构成素材所有权或许可证审查。
**配套文件**：`SITEMAP.yaml`（17 个抽样节点）与 `EXPERIENCE_BLUEPRINT.json` 为 2026-12-22 抽样基线，已被 64 路由全量镜像（`tools/mirror/build.py`）与 `content/` 实际数据取代，仅作历史参考。

## 一、审计方法与限制

本次审计从当前首页沿公开站内链接浏览，并直接打开已发现页面。没有访问认证区域、私有 API、源站服务器、管理后台或未公开数据。页面清单仅代表本次实际观察，不表示已枚举域名下所有 URL。

公开网站会持续变化。后续完整扫描必须保存带时间戳的 Snapshot、Redirect、Response Metadata、Screenshot、DOM Evidence 和 Checksum，以便区分网站变化与分析漂移。

本文只总结页面结构和业务含义。公开可见不代表可以复用照片、商标、文章、证书或其他受保护素材。除非权利人确认授权，试点只能使用已授权素材或自制替代材料。

## 二、Experience 分类

主要 Experience Kind：`product_catalog`。

组合能力：
- `brand_experience`：品牌定位、工厂和供应链故事；
- `content_site`：产品指南、采购知识、活动/新闻；
- `product_catalog`：系列、面料产品、规格、SKU 和分类导航；
- `workflow_experience`：Contact、Fabric Inquiry、Swatch Request 和报价准备。

本次观察没有证明存在 Cart、Checkout、Payment、Inventory Reservation 或 Order Management。没有进一步证据前，不得将当前网站定性为交易型 Commerce Storefront。

主要观察 Channel 为 Web。Mobile Responsive 是必须验证的目标，但本次文本审计没有完整验证移动端。

## 三、观察到的页面清单

| 页面/Route | 体验职责 | 主要内容和行为 |
|---|---|---|
| 首页 `/` | 品牌与目录入口 | Hero、3 个产品系列、服装用途入口、寄样步骤、公司价值主张、指标、联系、新闻和认证入口 |
| Rib & Stripe 系列 | 产品集合 | 观察到 12 条结果、系列筛选、规格摘要、采购指南、FAQ 和 Shortlist CTA |
| Textured & Essential 系列 | 产品集合 | 观察到 14 条结果、推荐选项、采购建议、FAQ 和 Product Card |
| Jacquard & Tweed-Look 系列 | 产品集合 | 观察到 8 条结果、装饰方向、采购指南、FAQ 和相关系列 |
| Breeze Rib Knit | 产品详情 | SKU、Composition、重量、总宽/可用宽、寄样条款和 FAQ |
| Bloom Rib Knit | 产品详情 | SKU、Composition、2x2 Rib Construction；重量单位/宽度依据不完整 |
| Leaf Jacquard Knit | 产品详情 | SKU、Composition、GSM、可用/总宽、花型确认建议和 Swatch CTA |
| Tweed-Look Check | 产品详情 | Composition、GSM、Width、相关产品和 FAQ |
| Women's Tops 指南 | 应用体验 | 3 种服装方向、关联产品、SKU、Composition、测量口径说明和样品建议 |
| Women's Dresses 指南 | 应用体验 | 3 种裙装方向、产品/SKU、版型/合身/垂坠/遮盖建议和样品 CTA |
| About Us | 公司介绍 | 服务指标、研发、品牌声明、产品和可持续发展定位 |
| Supply Chain | 能力介绍 | 制造/物流声明、供应商合作和配送中心 |
| Contact Us | 线索收集 | 联系人、电话、WhatsApp、Email、地址、询盘表单和验证码 |
| Blog Archive | 编辑内容 | 文章卡片、日期、摘要和归档导航 |
| Sample & Quotation Guide | 内容/转化支持 | 产品标识、样品类型、运输、MOQ、单位和报价细节 |
| Choose Fabric for Tops | 内容/应用支持 | 面料对比和采购建议 |
| Exhibition Story | 公司新闻 | 展会叙述及可持续发展声明 |

完整 Crawl 需逐条保存原始 URL、Canonical URL、最终 URL、状态码和采集时间。

## 四、初步领域模型

候选领域对象：
- FabricProduct、SKU、FabricCollection；
- FiberComposition、FabricConstruction；
- FabricMeasurement（数值、单位、测量依据、适用范围、来源和确认状态）；
- GarmentApplication、BuyingGuide；
- CompanyClaim、CertificationEvidence；
- ContactPerson、SamplingPolicy、Inquiry、SwatchRequest。

同一产品应作为可复用实体，被集合、详情、服装应用和询盘流程引用，不得在多个页面重复维护事实。

## 五、关键数据风险与待确认项

1. **Bloom Rib Knit 测量口径**：页面显示重量数值 220，但当前证据未能确认单位/测量依据；不得擅自规范化为 GSM。
2. **宽度字段**：区分 Total Width 与 Usable Width，保留测量范围、单位和来源。
3. **Composition**：结构化保存纤维成分及比例，不只存展示文案。
4. **MOQ 和寄样规则**：核对适用产品、数量、费用、快递责任和有效时间。
5. **公司/工厂/供应链声明**：产能、质量体系、认证、可持续发展和交付能力须有来源并经责任人审核。
6. **证书**：记录主体、编号、签发机构、有效期和适用范围证据。
7. **图片/文章**：公开可见不等于有复制、下载或再发布权。
8. **表单**：只检查字段、校验和交互，不在侦察阶段真实提交联系/询盘数据。

## 六、主要采购方旅程

1. 从品牌首页或搜索进入；
2. 按针织类型/用途发现系列；
3. 比较 SKU、Composition、结构和尺寸；
4. 阅读服装应用指南并筛选候选面料；
5. 查看样品和报价准备信息；
6. 选择产品并提交 Swatch/Inquiry 请求；
7. 销售人员人工跟进并确认技术/商业细节。

异常路径包括规格缺失、单位/依据不清、素材权利不明和表单失败；系统应要求确认或提供经验证的替代方式，不得推断或编造。

## 七、完整审计仍需工作

- 全域路由、分页、资源和重定向 Crawl；
- 桌面/移动截图、渲染 DOM 和主要交互状态；
- 全部产品、SKU、分类和文章清单；
- 图片/证书/文章的来源、权利和校验和；
- 表单字段、校验、隐私/Consent 状态；
- SEO Metadata、Structured Data、Sitemap 和外链关系；
- 业务方确认单位、测量依据、MOQ、寄样政策、证书及声明。

本文件是 P2 完整 Discovery 的初始证据，不得标记为“完整网站分析”，也不构成素材使用授权。
