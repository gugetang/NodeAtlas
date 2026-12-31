// NodeAtlas — SPA frontend (vanilla JS, no build step).
'use strict';

// ---------------- i18n ----------------
const LANGS = [
  { code: 'zh', label: '中文' }, { code: 'en', label: 'English' },
  { code: 'ja', label: '日本語' }, { code: 'ko', label: '한국어' },
  { code: 'ru', label: 'Русский' }, { code: 'fa', label: 'فارسی' },
];
const I18N = {
  zh: { home:'首页', products:'产品', providers:'全部商家', ranking:'排行', admin:'管理', account:'账号', login:'登录', register:'注册', logout:'退出',
    heroTitle:'便宜 VPS 优惠与实时库存监控', heroSub:'实时监控各家 VPS 商家的库存，帮你第一时间抢到好价。',
    inStock:'有货', totalProviders:'商家总数', totalProducts:'产品总数',
    featured:'推荐产品', recent:'最新产品', viewAll:'查看全部',
    filters:'筛选', location:'机房位置', price:'价格（月付）', cpu:'CPU', ram:'内存', storage:'硬盘', traffic:'流量', tags:'标签',
    virt:'虚拟化架构', cpuModel:'CPU 型号', disk:'硬盘类型', port:'端口速度', inStockOnly:'仅看有货', clearAll:'清空筛选', results:'个结果',
    sortBy:'排序', priceAsc:'价格从低到高', priceDesc:'价格从高到低', hot:'热度', newest:'最新上架', region:'按地区',
    cardView:'卡片', listView:'列表', searchPh:'搜索产品、商家、机房…', noResults:'没有找到符合条件的产品', noResultsHint:'试试换个关键词或清空筛选。',
    buy:'购买', outOfStock:'无货', delisted:'已下架', archiveSnapshot:'归档快照 {d}', buyOutOfStock:'缺货', unknownStock:'库存未知', needLoginStock:'需登录', needVerifyStock:'需验证', subscribe:'订阅', subscribed:'已订阅',
    details:'详情', compare:'对比', compareAdd:'加入对比', compareRemove:'移除', clearCompare:'清空', compareTitle:'产品对比', compareEmpty:'还没有选择商品，勾选 2–4 个商品进行对比。',
    perMonth:'/月', perYear:'/年', original:'原价', locations:'机房', locMore:'等 {n} 个', testIp:'测试 IP', views:'浏览', clicks:'点击', sourcePage:'来源页',
    email:'邮箱', password:'密码', name:'昵称', telegram:'Telegram 用户名', loginTitle:'登录', registerTitle:'注册账号',
    googleLogin:'使用 Google 账号登录', turnstileNotConfigured:'管理员尚未配置人机验证，暂时无法注册', turnstileFailed:'人机验证未通过',
    invalidCredentials:'用户名/邮箱或密码不正确', passwordTooShort:'密码至少 8 位', emailTaken:'该邮箱已被注册', invalidEmail:'邮箱格式不正确', verifyEmailTitle:'验证邮箱', verificationCode:'验证码', verifyCode:'验证', resendCode:'重新发送验证码', codeSent:'验证码已发送到 {email}，15 分钟内有效', codeExpired:'验证码已过期，请重新发送', invalidCode:'验证码不正确', emailNotConfigured:'邮箱发送未配置，请联系管理员', emailSendFailed:'验证码发送失败，请稍后再试', alreadyVerified:'该邮箱已验证', emailNotVerified:'邮箱尚未验证，请先验证',
    needsContact:'请先在账号页填写 Telegram 用户名或确认邮箱', accountSaved:'已保存', mySubscriptions:'我的订阅', ruleSubscriptions:'规则订阅', ruleHint:'补货或新品命中规则时通知你，留空表示不限。', ruleName:'规则名', ruleLocation:'地区（如 Los Angeles）', ruleMaxYear:'年付上限（USD）', ruleMaxMonth:'月付上限（USD）', ruleMinRam:'内存下限（MB）', ruleMinCpu:'CPU 下限（核）', ruleKeyword:'名称关键词', ruleAdd:'添加规则', noRules:'还没有规则订阅', ruleAny:'不限', subscriptionManage:'订阅管理', notifications:'通知记录',
    noSubscriptions:'还没有订阅任何商品', contactHint:'订阅后，补货通知会发到这里的联系方式。',
    scrape:'抓取商家', scrapeUrl:'商家网站地址', scrapeStart:'开始抓取', scrapePreview:'抓取预览', applyScrape:'确认入库', productsFound:'个商品',
    scrapeModeFull:'整站抓取', scrapeModeSingle:'单个抓取', scrapeModeSingleHint:'有专属适配器的商家自动整店导入；其余只抓这一个页面，不整站爬取', scrapeSingleBadge:'单个抓取 · 仅此一页',
    noProductsFound:'没有识别到商品，请检查网址或手动添加。', settings:'设置', stockInterval:'库存复查间隔（分钟，最小 1 分钟）', timezone:'项目时区', timezoneHint:'通知时间、每日自动备份/重抓（凌晨 3 点）按此时间', tgToken:'Telegram Bot Token',
    smtp:'SMTP 发件配置', google:'Google 一键登录', turnstile:'Cloudflare 人机验证', changePassword:'修改密码', currentPassword:'当前密码', newPassword:'新密码', confirmPassword:'确认新密码', passwordChanged:'密码已修改', passwordMismatch:'两次输入的新密码不一致', wrongCurrentPassword:'当前密码不正确', siteSettings:'站点设置', siteName:'站点名称', siteLogo:'站点 Logo', siteLogoHint:'Logo 图片地址，留空则不显示 Logo（默认 /logo.png）', bannerSettings:'横幅设置', navSettings:'导航设置', tagSettings:'标签设置', backupRestore:'备份与恢复', systemInfo:'系统信息', downloadBackup:'下载备份', restoreBackup:'恢复备份', restoreConfirm:'恢复将替换当前数据库并重启服务器，确定继续吗？', restoreDone:'备份已恢复，服务器正在重启', enableBanner:'启用横幅', autoplay:'自动播放', carouselInterval:'轮播间隔（秒）', slide:'轮播图', bannerImage:'图片地址', bannerTitle:'标题', bannerLink:'链接', bannerEmptyHint:'列表为空时显示默认的 5 张内置横幅；要隐藏横幅请关闭“启用横幅”。', tagLibrary:'标签管理', tagAdd:'添加标签', tagOrphans:'未入库标签', tagOrphansHint:'这些标签正被产品使用，但不在标签库里；加入后即可在产品编辑时勾选。', tagAdopt:'加入标签库', tagDeleteConfirm:'删除后将自动从已使用它的产品和专题中去掉，确定删除吗？', tagUsage:'{p} 个产品，{t} 个专题正在使用', tagSyncDone:'已同步：{p} 个产品，{t} 个专题', tagLibraryEmpty:'标签库还是空的，请先在后台菜单的标签库里添加标签。', tagType:'类型', tagTypeNav:'系统标签', tagTypeCustom:'自定义标签', tagFollowNav:'跟随导航标签', tagSelectNav:'选择导航标签', tagNavBound:'已绑定导航', tagFollowsNavNote:'该标签跟随导航标签，改名请去导航设置', tagNavAlreadyBound:'该导航标签已有跟随标签', tagGroupNav:'系统标签', tagGroupCustom:'自定义标签', continent:'洲', country:'国家', region:'地区', tagUnclassified:'未分类', deleteSelected:'删除选中', tagChipHint:'点击选中，再次点击取消；双击可改名', tagBatchDeleteConfirm:'确定删除选中的 {n} 个标签吗？删除后将自动从已使用它们的产品和专题中去掉。', tagBatchDeleteFailed:'{n} 个标签删除失败：{names}', tagTypeLocation:'位置标签', tagNavHiddenNote:'跟随导航的标签不在此显示，在导航设置里管理。', tagOrphanLocations:'未入库机房', tagOrphanLocationsHint:'这些机房名正被产品使用，但不在位置库里；加入后即可在设置商品时勾选。', locationInputPh:'输入机房，回车添加…', locationInputHint:'输入时自动匹配位置库；没有匹配也可以直接按输入值添加。', locCascadeSearchPh:'搜索国家、州或城市…', locCascadeHint:'悬停国家查看州，悬停州查看城市；点击城市可编辑', locCascadeNoMatch:'没有匹配的位置', locCascadeEditHint:'点击一个城市来编辑它', cardDisplay:'卡片显示', cardDragHint:'勾选控制显示或隐藏，卡片顺序固定', seconds:'秒', accountSecurity:'账号安全', notifySettings:'通知设置', loginSettings:'登录设置', users:'用户', subscriptions:'订阅', dbSize:'数据库大小', uptime:'运行时间', selectBackupFile:'选择备份文件', restore:'恢复', save:'保存', saved:'已保存', edit:'编辑', delete:'删除', add:'添加',
    confirmDelete:'确定删除吗？', stockCheckNow:'立即检查库存', scrapeJobs:'抓取记录', website:'网站', logo:'Logo', description:'简介', company:'公司',
    founded:'成立年份', rating:'评分', premium:'推荐', verified:'已验证', stock:'库存', actions:'操作', back:'返回', loading:'加载中…',
    prev:'上一页', next:'下一页', page:'第', of:'页，共', loginRequired:'请先登录', adminRequired:'需要管理员权限', goLogin:'去登录',
    productDetail:'产品详情', providerProducts:'该商家产品', inStockCount:'在售', foundedYear:'成立于', companyLbl:'公司', ratingLbl:'评分',
    ramLbl:'内存', storageLbl:'硬盘', trafficLbl:'流量', unlimited:'不限量', ipv4Lbl:'IPv4', ipv6Lbl:'IPv6', ipLbl:'IP', archLbl:'架构', portLbl:'端口', diskLbl:'硬盘类型',
    virtLbl:'虚拟化', containerTypeLbl:'容器类型', cpuModelLbl:'CPU 型号', cpuLbl:'CPU', priceLbl:'价格', updatedAt:'库存检查时间', buyNow:'立即购买',
    home_desc:'便宜 VPS 优惠与实时库存监控', footer:'数据来自各商家官网与公开列表，价格以商家页面为准。',
    registerFirst:'还没有账号？', loginFirst:'已有账号？', logoutOk:'已退出', welcome:'你好', myAccount:'我的账号', saveAccount:'保存账号',
    adminProviders:'商家管理', adminProducts:'产品管理', adminSettings:'系统设置', adminScrape:'添加商品', adminJobs:'抓取记录', siteStats:'站点统计', userManagement:'用户管理', totalVisits:'总访问量', uniqueVisitors:'独立访客', todayVisits:'今日访问', retentionNote:'访问记录保留 30 天，过期自动清理', byCountry:'按地区', byDay:'按日期', recentVisits:'最近访问', clearStats:'清空统计', clearStatsConfirm:'确定要清空全部访问统计吗？', cleanExpired:'清理过期数据', cleanExpiredConfirm:'确定清理 30 天前的访问记录、过期会话和旧抓取记录吗？', cleaned:'已清理', noVisits:'暂无访问记录', noUsers:'暂无用户', view:'查看', backToList:'返回列表', deleteUser:'删除用户', deleteUserConfirm:'确定删除该用户吗？其订阅也会一并删除。', userDeleted:'用户已删除', noNotifications:'暂无通知', registeredAt:'注册时间', subCount:'订阅数', isAdmin:'管理员', yes:'是', no:'否', channel:'渠道', message:'消息',
    smtpHost:'SMTP 服务器', smtpPort:'端口', smtpSecure:'SSL', smtpUser:'用户名', smtpPass:'密码', smtpFrom:'发件人',
    googleClientId:'Google Client ID', googleClientSecret:'Google Client Secret', turnstileSiteKey:'Turnstile Site Key', turnstileSecretKey:'Turnstile Secret Key',
    applied:'已入库', skippedDup:'跳过重复', newProvider:'新商家', addProvider:'添加商家', addProduct:'添加产品',
    total:'总计', hotScore:'热度', pendingConfig:'未配置', pendingLink:'需先给机器人发消息', sent:'已发送', failed:'发送失败',
    selectLang:'语言', followSystem:'跟随系统', followSystemLang:'跟随系统语言', theme:'主题', themeLight:'浅色', themeDark:'深色', currency:'货币', searchSuggest:'建议', all:'全部', min:'最小', max:'最大',
    status:'状态', createdAt:'创建时间', url:'地址', result:'结果', noJobs:'暂无记录', editProduct:'编辑产品', editProvider:'编辑商家',
    buyUrl:'购买链接', sourceUrl:'来源链接', featuredLbl:'推荐', hotLbl:'热度值', slug:'标识', required:'必填', optional:'可选',
    scrapeNote:'抓取是启发式识别，不同商家版式差异大，结果请核对后再入库。',
    scrapeRules:'规则库', ruleName:'规则名称', ruleKind:'规则类型', rulePriority:'优先级', ruleEnabled:'启用', ruleUrlPatterns:'URL 特征（每行一个，含则适用）', rulePagePatterns:'页面特征（每行一个，页面含则适用）', ruleSelectors:'选择器（每行一个）', ruleOnlyWhenFew:'仅在已认出商品很少时运行', ruleHeadingTags:'标题标签', ruleAdd:'添加规则', ruleEdit:'编辑规则', ruleFound:'认出', ruleSkipped:'跳过', ruleApplied:'已应用', ruleMoveUp:'上移', ruleMoveDown:'下移', ruleDeleteConfirm:'确定删除这条规则吗？', ruleShared:'共享规则', ruleProviderOnly:'专属规则', ruleSaved:'规则已保存', ruleDeleted:'规则已删除',
    kindSelector:'选择器', kindHeading:'标题分段', kindLabelPrices:'标签式价格', kindIconSpecs:'图标规格', kindArchive:'归档兜底', kindArchiveHistory:'归档历史', kindTwinDedup:'孪生去重', kindFourSpecs:'四项齐全',
    scrapeConfig:'抓取配置', scrapeConfigEntry:'入口 URL', scrapeConfigExclude:'排除路径（每行一个）', scrapeConfigInclude:'仅包含路径（每行一个，空=全部）', scrapeConfigSitemap:'使用 sitemap 发现链接', scrapeConfigFollowLinks:'跟进页面内同站链接', scrapeConfigMaxPages:'最多页面', scrapeConfigMaxProducts:'最多商品', scrapePrefer:'优先使用规则', scrapeDisable:'禁用规则', scrapeProviderRule:'专属规则', scrapeConfigNoSaved:'未保存过配置，当前使用种子默认值', scrapeConfigSaved:'配置已保存', scrapeConfigReset:'恢复默认', scrapeTest:'测试抓取', scrapeTestRun:'运行测试抓取', scrapeTestHint:'فقط شناسایی اجرا می‌شود و چیزی ذخیره نمی‌شود. پس از تأیید، تنظیمات را ذخیره کنید.', reviewSnippet:'گزیده', scrapeTestHint:'Только распознавание, ничего не сохраняется. Сохраните настройки после проверки.', reviewSnippet:'Фрагмент', scrapeTestHint:'식별만 실행하고 저장하지 않습니다. 확인 후 설정을 저장하세요.', reviewSnippet:'발췌', scrapeTestHint:'識別のみ実行し、保存はしません。確認後に設定を保存してください。', reviewSnippet:'抜粋', scrapeTestHint:'Dry run only — nothing is saved. Save the config after confirming the result.', reviewSnippet:'Snippet', scrapeTestHint:'只跑识别不入库，确认无误再保存。', reviewSnippet:'片段',
    ruleResults:'各规则认出情况', pageChecks:'页面四项判定', pageCheckIsProduct:'是否商品', pageCheckProducts:'认出数', reviewList:'待复核（缺一项）', reviewMissing:'缺',
    liveCount:'在售', historyCount:'历史', archiveStatus:'归档', scrapeConfigBtn:'抓取配置', recheckNote:'间隔小于 1 分钟时自动按 1 分钟执行。',
    tgHint:'订阅者需先给机器人发一次消息，通知才能送达。', smtpHint:'留空则不发邮件通知。',
    noProviders:'暂无商家', noRanking:'暂无排行数据', backHome:'回首页', notFound:'页面不存在',
    navBudget:'实惠', navPremium:'高端', navPerformance:'性能', navDedicated:'独服', navUnlock:'解锁', navRoutes:'线路',
    navBudgetDesc:'月付 2 美元以下的高性价比套餐。', navPremiumDesc:'优质线路与高端套餐。', navPerformanceDesc:'强劲 CPU 与高速硬盘的高性能套餐。',
    navDedicatedDesc:'独立服务器（独服）产品。', navUnlockDesc:'支持流媒体解锁的套餐。', navRoutesDesc:'优质线路（CN2、9929、BGP 等）。',
    budgetPlans:'实惠套餐', premiumPlans:'高端套餐', hotProducts:'热度产品', myAlerts:'我的提醒',
    homeEmpty:'暂无可展示的产品。首页分区只展示管理员添加的真实商家产品，默认商家产品可在全部产品和分类里查看。',
    domestic:'境内商家', overseas:'境外商家', regionUnset:'未设置', regionLabel:'归属地', defaultProvider:'默认商家',
    tgContact:'TG 联系方式', contactUs:'联系我们', cooperation:'合作', copyrightNotice:'版权声明',
    footerContact:'页脚联系方式', footerEmail:'联系邮箱', footerTelegram:'联系 Telegram', contactNotPublic:'站长暂未公开联系方式',
    navTagsAdmin:'导航标签管理', navTagName:'标签名称', navTagMatch:'匹配规则', matchKeywords:'关键词', matchTags:'标签',
    moveUp:'上移', moveDown:'下移', navTagTitle:'页面标题', navTagDesc:'页面简介', addNavTag:'新增标签',
    matchMode:'匹配方式', matchByKeyword:'按关键词', matchByTag:'按标签', matchPrice:'价格区间', minPrice:'最低价', maxPrice:'最高价',
    quickLinks:'快速链接', promoLinks:'推广链接', about:'关于', siteIntroLabel:'站点介绍', privacy:'隐私政策', changelog:'更新日志', coopFeedback:'合作/反馈', leaveMessage:'留言', messageTitle:'给站长留言', messageHint:'留言只有站长能看到，不会公开展示。', messageNickname:'昵称', messageContact:'联系方式（邮箱 / Telegram）', messageContent:'留言内容', messageSubmit:'提交留言', messageSent:'留言已提交，站长会尽快查看。', messageFieldsRequired:'请填写昵称、联系方式和留言内容', messageTooLong:'留言内容太长，请精简后再提交', messageTooFrequent:'提交太频繁，请稍后再试', adminMessages:'留言', unreadMessages:'未读留言', noMessages:'暂无留言', markRead:'标记已读', markUnread:'标记未读', markAllRead:'全部标为已读', messageRead:'已读', messageUnread:'未读', privacyBody:'本站仅收集订阅补货通知所需的邮箱或 Telegram 用户名，以及账号登录信息；访问统计仅用于站点运营，不出售个人数据。订阅可随时取消，取消后相关联系方式即删除。', changelogEmpty:'暂无更新记录。', footerDesc:'NodeAtlas 是 VPS 优惠与补货监控站：收录各家商家的套餐、价格与实时库存，热门特价自动发现，缺货套餐可订阅补货通知（不用注册，填邮箱或 TG 即可）。支持按商家、机房、配置、价格、线路标签筛选对比，价格只显示商家实际计费周期，不折算。库存与价格由程序定时探测商家页面，下单前请以商家官网为准。', aboutBody:'NodeAtlas 是 VPS 优惠与补货监控站：收录各家商家的套餐、价格与实时库存，热门特价自动发现，缺货套餐可订阅补货通知（不用注册，填邮箱或 TG 即可）。支持按商家、机房、配置、价格、线路标签筛选对比，价格只显示商家实际计费周期，不折算。库存与价格由程序定时探测商家页面，下单前请以商家官网为准。',
    contactBody:'如果你是商家，想上架产品或纠正信息，欢迎联系站长；普通访客反馈问题也可以通过以下方式联系我们。',
    coopBody:'我们欢迎 VPS 商家合作：产品收录、促销推广、库存监控对接。合作请先联系站长，说明商家名称、官网和合作方式。',
    copyrightBody:'本站收录的商家名称、Logo 与产品信息版权归各商家所有；本站内容仅供选购参考，价格与库存以商家官网为准。发现侵权内容请联系站长处理。' , bindMethods:'绑定登录方式', bindGoogle:'绑定谷歌', bindTelegram:'绑定 TG', bindAction:'绑定', unbind:'解绑', bound:'已绑定', notBound:'未绑定', sendBindCode:'发送验证码', bindCodeSent:'绑定验证码已发送到 {email}，5 分钟内有效', needBindCode:'请先发送并填写邮箱验证码', confirmBind:'确认绑定', confirmUnbind:'确认解绑', bindSuccess:'绑定成功', unbindSuccess:'解绑成功', alreadyBound:'该登录方式已绑定', alreadyBoundOther:'该账号已绑定其他本站账号', notBoundError:'该登录方式尚未绑定', codeLocked:'验证码错误次数过多，请重新发送验证码', tgBindHint:'请在 Telegram 中给机器人 {bot} 发送验证码 {code}，然后点“确认绑定”', tgLoginHint:'请在 Telegram 中给机器人 {bot} 发送验证码 {code}，然后点“我已发送，登录”', tgNotConfigured:'管理员尚未配置 Telegram Bot，暂时无法绑定 TG', telegramProofNotFound:'未收到您发送给机器人的验证码，请先在 Telegram 里发送再确认', telegramProofInvalid:'Telegram 验证码不正确或已过期', telegramProofExpired:'Telegram 验证码已过期，请重新获取', googleNotBound:'该谷歌账号已解绑，请重新绑定后再登录', telegramNotBound:'该 TG 账号未绑定本站账号，无法登录', bindHistory:'绑定记录', telegramLogin:'使用 Telegram 登录', tgSentLogin:'我已发送，登录', getTgCode:'获取 TG 验证码', loginId:'用户名或邮箱', username:'用户名', usernameReadonly:'用户名不可修改', changeEmail:'修改邮箱', newEmail:'新邮箱', sendCode:'发送验证码', codeTooFrequent:'验证码发送太频繁，请稍后再试', changeCodeSent:'验证码已发送到 {email}，5 分钟内有效', needChangeCode:'请先发送并填写验证码', adminNoCode:'管理员修改无需验证码', usernameTaken:'该用户名已被占用', usernameRequired:'用户名不能为空', invalidUsername:'用户名不能包含空格或 @，长度不超过 64 个字符', emailChanged:'邮箱已修改', success:'成功', forgotPassword:'忘记密码', forgotHint:'输入用户名或邮箱，我们会把验证码发送到注册邮箱', resetCodeSent:'找回验证码已发送到 {email}，5 分钟内有效', resetPassword:'重置密码', passwordReset:'密码已重置，请使用新密码登录', accountNotFound:'账号不存在', backToLogin:'返回登录' },
  en: { home:'Home', products:'Products', providers:'Providers', ranking:'Ranking', admin:'Admin', account:'Account', login:'Log in', register:'Sign up', logout:'Log out',
    heroTitle:'Cheap VPS Deals & Real-Time Stock Monitor', heroSub:'Real-time monitoring of VPS providers inventory — never miss a restock.',
    inStock:'Products In Stock', totalProviders:'Total Providers', totalProducts:'Total Products',
    featured:'Featured', recent:'Recent Products', viewAll:'View all',
    filters:'Filters', location:'Location', price:'Price (monthly)', cpu:'CPU', ram:'RAM', storage:'Storage', traffic:'Traffic', tags:'Tags',
    virt:'Virtualization', cpuModel:'CPU Model', disk:'Disk Type', port:'Port Speed', inStockOnly:'In-stock only', clearAll:'Clear all', results:'results',
    sortBy:'Sort', priceAsc:'Price: low to high', priceDesc:'Price: high to low', hot:'Popularity', newest:'Newest', region:'By region',
    cardView:'Cards', listView:'List', searchPh:'Search products, providers, locations…', noResults:'No products match your filters', noResultsHint:'Try another keyword or clear the filters.',
    buy:'Buy', outOfStock:'Out of Stock', delisted:'Delisted', archiveSnapshot:'Archive snapshot {d}', buyOutOfStock:'Out of Stock', unknownStock:'Stock unknown', needLoginStock:'Login required', needVerifyStock:'Verification required', subscribe:'Subscribe', subscribed:'Subscribed',
    details:'Details', compare:'Compare', compareAdd:'Add to compare', compareRemove:'Remove', clearCompare:'Clear', compareTitle:'Product Comparison', compareEmpty:'No products selected yet. Pick 2–4 products to compare.',
    perMonth:'/mo', perYear:'/yr', original:'Original', locations:'Locations', locMore:'+{n}', testIp:'Test IP', views:'views', clicks:'clicks', sourcePage:'Source page',
    email:'Email', password:'Password', name:'Name', telegram:'Telegram username', loginTitle:'Log in', registerTitle:'Create account',
    googleLogin:'Continue with Google', turnstileNotConfigured:'The admin has not configured human verification, registration is unavailable for now', turnstileFailed:'Human verification failed',
    invalidCredentials:'Wrong username/email or password', passwordTooShort:'Password must be at least 8 characters', emailTaken:'This email is already registered', invalidEmail:'Invalid email format', verifyEmailTitle:'Verify Email', verificationCode:'Verification Code', verifyCode:'Verify', resendCode:'Resend Code', codeSent:'Verification code sent to {email}, valid for 15 minutes', codeExpired:'Code expired, please resend', invalidCode:'Invalid verification code', emailNotConfigured:'Email sending is not configured, please contact the admin', emailSendFailed:'Failed to send the code, please try again later', alreadyVerified:'This email is already verified', emailNotVerified:'Email not verified yet, please verify first',
    needsContact:'Please add your Telegram username or confirm your email on the Account page first', accountSaved:'Saved', mySubscriptions:'My Subscriptions', ruleSubscriptions:'Rule Subscriptions', ruleHint:'Get notified when a restock or new product matches. Empty means no limit.', ruleName:'Rule name', ruleLocation:'Location (e.g. Los Angeles)', ruleMaxYear:'Max yearly price (USD)', ruleMaxMonth:'Max monthly price (USD)', ruleMinRam:'Min RAM (MB)', ruleMinCpu:'Min CPU cores', ruleKeyword:'Name keyword', ruleAdd:'Add rule', noRules:'No rule subscriptions yet', ruleAny:'any', subscriptionManage:'Manage Subscriptions', notifications:'Notification Log',
    noSubscriptions:'No subscriptions yet', contactHint:'Restock alerts will be sent to the contact info here.',
    scrape:'Scrape Provider', scrapeUrl:'Provider website URL', scrapeStart:'Start scraping', scrapePreview:'Scrape preview', applyScrape:'Save to catalog', productsFound:'products',
    scrapeModeFull:'Full site', scrapeModeSingle:'Single page', scrapeModeSingleHint:'Providers with an adapter import the whole catalog; others scrape only this page', scrapeSingleBadge:'Single page · this page only',
    noProductsFound:'No products recognized. Check the URL or add products manually.', settings:'Settings', stockInterval:'Stock recheck interval (minutes, min 1)', timezone:'Project timezone', timezoneHint:'Notification times and daily backup/rescrape (03:00) use this timezone', tgToken:'Telegram Bot Token',
    smtp:'SMTP Settings', google:'Google One-Click Login', turnstile:'Cloudflare Turnstile', changePassword:'Change Password', currentPassword:'Current Password', newPassword:'New Password', confirmPassword:'Confirm New Password', passwordChanged:'Password changed', passwordMismatch:'New passwords do not match', wrongCurrentPassword:'Current password is incorrect', siteSettings:'Site Settings', siteName:'Site Name', siteLogo:'Site Logo', siteLogoHint:'Logo image URL — leave empty to hide the logo (default /logo.png)', bannerSettings:'Banner Settings', navSettings:'Navigation Settings', tagSettings:'Tag Settings', backupRestore:'Backup & Restore', systemInfo:'System Info', downloadBackup:'Download Backup', restoreBackup:'Restore Backup', restoreConfirm:'Restoring will replace the current database and restart the server. Continue?', restoreDone:'Backup restored, server is restarting', enableBanner:'Enable Banner', autoplay:'Autoplay', carouselInterval:'Carousel Interval (seconds)', slide:'Slide', bannerImage:'Image URL', bannerTitle:'Title', bannerLink:'Link', bannerEmptyHint:'When the list is empty, the 5 built-in banners are shown. Turn off “Enable Banner” to hide the carousel.', tagLibrary:'Tag Library', tagAdd:'Add tag', tagOrphans:'Tags not in the library', tagOrphansHint:'These tags are used by products but are not in the library yet. Add them to make them selectable when editing products.', tagAdopt:'Add to library', tagDeleteConfirm:'It will be removed automatically from products and topics using it. Delete?', tagUsage:'{p} products, {t} topics use it', tagSyncDone:'Synced: {p} products, {t} topics', tagLibraryEmpty:'The tag library is empty. Add tags in Tag Library in the admin menu first.', tagType:'Type', tagTypeNav:'System tags', tagTypeCustom:'Custom tags', tagFollowNav:'Follow nav tag', tagSelectNav:'Choose nav tag', tagNavBound:'Bound to nav', tagFollowsNavNote:'This tag follows a nav tag; rename it in Navigation settings', tagNavAlreadyBound:'This nav tag already has a following tag', tagGroupNav:'System tags', tagGroupCustom:'Custom tags', continent:'Continent', country:'Country', region:'Region', tagUnclassified:'Uncategorized', deleteSelected:'Delete selected', tagChipHint:'Click to select, click again to deselect; double-click to rename', tagBatchDeleteConfirm:'Delete the {n} selected tags? They will be removed automatically from products and topics using them.', tagBatchDeleteFailed:'Failed to delete {n} tags: {names}', tagTypeLocation:'Location tags', tagNavHiddenNote:'Tags that follow nav topics are hidden here; manage them in Navigation settings.', tagOrphanLocations:'Locations not in the library', tagOrphanLocationsHint:'These location names are used by products but are not in the location library yet. Add them to make them selectable when editing products.', locationInputPh:'Type a location, Enter to add…', locationInputHint:'Matches the location library as you type; unmatched input can still be added as-is.', locCascadeSearchPh:'Search countries, states or cities…', locCascadeHint:'Hover a country to see its states, hover a state to see its cities; click a city to edit it', locCascadeNoMatch:'No matching locations', locCascadeEditHint:'Click a city to edit it', cardDisplay:'Card Display', cardDragHint:'Check to show or hide; card order is fixed', seconds:'seconds', accountSecurity:'Account Security', notifySettings:'Notification Settings', loginSettings:'Login Settings', users:'Users', subscriptions:'Subscriptions', dbSize:'Database size', uptime:'Uptime', selectBackupFile:'Choose backup file', restore:'Restore', save:'Save', saved:'Saved', edit:'Edit', delete:'Delete', add:'Add',
    confirmDelete:'Are you sure you want to delete it?', stockCheckNow:'Check stock now', scrapeJobs:'Scrape Jobs', website:'Website', logo:'Logo', description:'Description', company:'Company',
    founded:'Founded', rating:'Rating', premium:'Premium', verified:'Verified', stock:'Stock', actions:'Actions', back:'Back', loading:'Loading…',
    prev:'Previous', next:'Next', page:'Page', of:'of', loginRequired:'Please log in first', adminRequired:'Admin access required', goLogin:'Go to login',
    productDetail:'Product Details', providerProducts:'Products from this provider', inStockCount:'In stock', foundedYear:'Founded', companyLbl:'Company', ratingLbl:'Rating',
    ramLbl:'RAM', storageLbl:'Storage', trafficLbl:'Traffic', unlimited:'Unlimited', ipv4Lbl:'IPv4', ipv6Lbl:'IPv6', ipLbl:'IP', archLbl:'Architecture', portLbl:'Port', diskLbl:'Disk type',
    virtLbl:'Virtualization', containerTypeLbl:'Container Type', cpuModelLbl:'CPU model', cpuLbl:'CPU', priceLbl:'Price', updatedAt:'Last stock check', buyNow:'Buy now',
    home_desc:'Cheap VPS deals and real-time stock monitoring', footer:'Data comes from provider websites and public listings; the provider page is authoritative for prices.',
    registerFirst:'No account yet?', loginFirst:'Already have an account?', logoutOk:'Logged out', welcome:'Hello', myAccount:'My Account', saveAccount:'Save account',
    adminProviders:'Providers', adminProducts:'Products', adminSettings:'Settings', adminScrape:'Add Products', adminJobs:'Scrape Jobs', siteStats:'Site Stats', userManagement:'User Management', totalVisits:'Total Visits', uniqueVisitors:'Unique Visitors', todayVisits:'Visits Today', retentionNote:'Visit records are kept for 30 days and auto-cleaned when expired', byCountry:'By Country', byDay:'By Day', recentVisits:'Recent Visits', clearStats:'Clear Stats', clearStatsConfirm:'Clear all visit statistics?', cleanExpired:'Clean Expired Data', cleanExpiredConfirm:'Clean visit records older than 30 days, expired sessions and old scrape records?', cleaned:'Cleaned', noVisits:'No visit records yet', noUsers:'No users yet', view:'View', backToList:'Back to List', deleteUser:'Delete User', deleteUserConfirm:'Delete this user? Their subscriptions will be deleted too.', userDeleted:'User deleted', noNotifications:'No notifications', registeredAt:'Registered', subCount:'Subscriptions', isAdmin:'Admin', yes:'Yes', no:'No', channel:'Channel', message:'Message',
    smtpHost:'SMTP Host', smtpPort:'Port', smtpSecure:'SSL', smtpUser:'Username', smtpPass:'Password', smtpFrom:'From address',
    googleClientId:'Google Client ID', googleClientSecret:'Google Client Secret', turnstileSiteKey:'Turnstile Site Key', turnstileSecretKey:'Turnstile Secret Key',
    applied:'Saved', skippedDup:'duplicates skipped', newProvider:'New provider', addProvider:'Add provider', addProduct:'Add product',
    total:'Total', hotScore:'Hot score', pendingConfig:'Not configured', pendingLink:'Message the bot first', sent:'Sent', failed:'Failed',
    selectLang:'Language', followSystem:'Follow system', followSystemLang:'Follow system language', theme:'Theme', themeLight:'Light', themeDark:'Dark', currency:'Currency', searchSuggest:'Suggestions', all:'All', min:'Min', max:'Max',
    status:'Status', createdAt:'Created', url:'URL', result:'Result', noJobs:'No records yet', editProduct:'Edit product', editProvider:'Edit provider',
    buyUrl:'Buy URL', sourceUrl:'Source URL', featuredLbl:'Featured', hotLbl:'Hot score', slug:'Slug', required:'Required', optional:'Optional',
    scrapeNote:'Scraping is heuristic — provider layouts differ, so review the results before saving.',
    scrapeRules:'Rule Library', ruleName:'Rule name', ruleKind:'Rule type', rulePriority:'Priority', ruleEnabled:'Enabled', ruleUrlPatterns:'URL features (one per line, applies when contained)', rulePagePatterns:'Page features (one per line, applies when the page contains them)', ruleSelectors:'Selectors (one per line)', ruleOnlyWhenFew:'Only run when few products found so far', ruleHeadingTags:'Heading tags', ruleAdd:'Add rule', ruleEdit:'Edit rule', ruleFound:'Found', ruleSkipped:'Skipped', ruleApplied:'Applied', ruleMoveUp:'Move up', ruleMoveDown:'Move down', ruleDeleteConfirm:'Delete this rule?', ruleShared:'Shared rule', ruleProviderOnly:'Provider rule', ruleSaved:'Rule saved', ruleDeleted:'Rule deleted',
    kindSelector:'Selector', kindHeading:'Heading sections', kindLabelPrices:'Label prices', kindIconSpecs:'Icon specs', kindArchive:'Archive fallback', kindArchiveHistory:'Archive history', kindTwinDedup:'Twin dedup', kindFourSpecs:'Four specs',
    scrapeConfig:'Scrape config', scrapeConfigEntry:'Entry URL', scrapeConfigExclude:'Exclude paths (one per line)', scrapeConfigInclude:'Include only paths (one per line, empty = all)', scrapeConfigSitemap:'Discover links via sitemap', scrapeConfigFollowLinks:'Follow same-site links on pages', scrapeConfigMaxPages:'Max pages', scrapeConfigMaxProducts:'Max products', scrapePrefer:'Prefer rules', scrapeDisable:'Disable rules', scrapeProviderRule:'Provider rule', scrapeConfigNoSaved:'No config saved yet — using seed defaults', scrapeConfigSaved:'Config saved', scrapeConfigReset:'Reset to defaults', scrapeTest:'Test scrape', scrapeTestRun:'Run test scrape',
    ruleResults:'Per-rule results', pageChecks:'Four-spec page checks', pageCheckIsProduct:'Is product', pageCheckProducts:'Products', reviewList:'Needs review (missing one item)', reviewMissing:'Missing',
    liveCount:'In sale', historyCount:'History', archiveStatus:'Archive', scrapeConfigBtn:'Scrape config', recheckNote:'Values under 1 minute are clamped to 1 minute.',
    tgHint:'Subscribers must message the bot once before notifications can be delivered.', smtpHint:'Leave empty to disable email notifications.',
    noProviders:'No providers yet', noRanking:'No ranking data yet', backHome:'Back to home', notFound:'Page not found',
    navBudget:'Budget', navPremium:'Premium', navPerformance:'Performance', navDedicated:'Dedicated', navUnlock:'Unlock', navRoutes:'Routes',
    navBudgetDesc:'Great-value plans under $2/month.', navPremiumDesc:'Premium routes and high-end plans.', navPerformanceDesc:'High-performance plans with strong CPUs and fast disks.',
    navDedicatedDesc:'Dedicated server products.', navUnlockDesc:'Plans that unblock streaming services.', navRoutesDesc:'Premium routes (CN2, 9929, BGP and more).',
    budgetPlans:'Budget Plans', premiumPlans:'Premium Plans', hotProducts:'Hot Products', myAlerts:'My Alerts',
    homeEmpty:'No products to show yet. Home sections only list products from real providers added by the admin; default providers appear in the full catalog and categories.',
    domestic:'Domestic', overseas:'Overseas', regionUnset:'Not set', regionLabel:'Region', defaultProvider:'Default provider',
    tgContact:'Telegram contact', contactUs:'Contact Us', cooperation:'Partnership', copyrightNotice:'Copyright',
    footerContact:'Footer contact', footerEmail:'Contact email', footerTelegram:'Contact Telegram', contactNotPublic:'The site owner has not published contact details yet',
    navTagsAdmin:'Navigation Tags', navTagName:'Tag name', navTagMatch:'Match rules', matchKeywords:'Keywords', matchTags:'Tags',
    moveUp:'Move up', moveDown:'Move down', navTagTitle:'Page title', navTagDesc:'Page description', addNavTag:'Add tag',
    matchMode:'Match by', matchByKeyword:'Keywords', matchByTag:'Tags', matchPrice:'Price range', minPrice:'Min price', maxPrice:'Max price',
    quickLinks:'Quick Links', promoLinks:'Promotion Links', about:'About', siteIntroLabel:'About the Site', privacy:'Privacy Policy', changelog:'Changelog', coopFeedback:'Partnership / Feedback', leaveMessage:'Leave a message', messageTitle:'Message the site owner', messageHint:'Only the site owner can see your message. It is never shown publicly.', messageNickname:'Nickname', messageContact:'Contact (email / Telegram)', messageContent:'Message', messageSubmit:'Send message', messageSent:'Message sent. The site owner will review it soon.', messageFieldsRequired:'Please fill in nickname, contact and message', messageTooLong:'Message is too long, please shorten it', messageTooFrequent:'Too many messages, please try again later', adminMessages:'Messages', unreadMessages:'Unread messages', noMessages:'No messages yet', markRead:'Mark read', markUnread:'Mark unread', markAllRead:'Mark all read', messageRead:'Read', messageUnread:'Unread', privacyBody:'We only collect the email or Telegram username needed for restock notifications and account login. Visit statistics are used for site operation only; personal data is never sold. Unsubscribing deletes the related contact details.', changelogEmpty:'No changelog entries yet.', footerDesc:'NodeAtlas lists VPS deals and live stock from providers around the world, helping you find the right server at the right price.',
    contactBody:'Providers who want to list products or correct information are welcome to contact the site owner; visitors can also use the contacts below to report issues.',
    coopBody:'We welcome partnerships with VPS providers: product listings, promo features and stock-monitoring integration. Please contact the site owner with your provider name, website and how you would like to work together.',
    copyrightBody:'Provider names, logos and product information belong to their respective owners. Content on this site is for reference only; prices and stock are authoritative on the provider website. Contact the site owner to report any infringement.' , bindMethods:'Link login methods', bindGoogle:'Link Google', bindTelegram:'Link Telegram', bindAction:'Link', unbind:'Unlink', bound:'Linked', notBound:'Not linked', sendBindCode:'Send code', bindCodeSent:'Binding code sent to {email}, valid for 5 minutes', needBindCode:'Send the email code first and enter it above', confirmBind:'Confirm link', confirmUnbind:'Confirm unlink', bindSuccess:'Linked', unbindSuccess:'Unlinked', alreadyBound:'This login method is already linked', alreadyBoundOther:'This account is already linked to another account here', notBoundError:'This login method is not linked yet', codeLocked:'Too many wrong codes, please request a new code', tgBindHint:'Send the code {code} to the bot {bot} in Telegram, then click “Confirm link”', tgLoginHint:'Send the code {code} to the bot {bot} in Telegram, then click “I sent it, log in”', tgNotConfigured:'The admin has not configured the Telegram bot, linking is unavailable', telegramProofNotFound:'The bot has not received your code yet. Send it in Telegram first, then confirm', telegramProofInvalid:'Telegram code is invalid or expired', telegramProofExpired:'Telegram code expired, please request a new one', googleNotBound:'This Google account was unlinked. Link it again to log in', telegramNotBound:'This Telegram account is not linked to any account here', bindHistory:'Link history', telegramLogin:'Log in with Telegram', tgSentLogin:'I sent it, log in', getTgCode:'Get Telegram code', loginId:'Username or email', username:'Username', usernameReadonly:'Username cannot be changed', changeEmail:'Change email', newEmail:'New email', sendCode:'Send code', codeTooFrequent:'Code sent too frequently, please try again later', changeCodeSent:'Verification code sent to {email}, valid for 5 minutes', needChangeCode:'Please send and enter the verification code first', adminNoCode:'Admins can change this without a verification code', usernameTaken:'This username is already taken', usernameRequired:'Username is required', invalidUsername:'Username cannot contain spaces or @, and must be at most 64 characters', emailChanged:'Email changed', scrapeTestHint:'Dry run only — nothing is saved. Save the config after confirming the result.', reviewSnippet:'Snippet', success:'Done', forgotPassword:'Forgot password', forgotHint:'Enter your username or email — we will send a code to your registered email', resetCodeSent:'Recovery code sent to {email}, valid for 5 minutes', resetPassword:'Reset password', passwordReset:'Password reset. Please log in with your new password', accountNotFound:'Account not found', backToLogin:'Back to login' },
  ja: { home:'ホーム', products:'商品', providers:'プロバイダ', ranking:'ランキング', admin:'管理', account:'アカウント', login:'ログイン', register:'登録', logout:'ログアウト',
    heroTitle:'格安 VPS セールと在庫リアルタイム監視', heroSub:'各社 VPS の在庫をリアルタイムで監視し、再入荷を逃しません。',
    inStock:'在庫あり商品', totalProviders:'プロバイダ数', totalProducts:'商品総数',
    featured:'注目商品', recent:'新着商品', viewAll:'すべて見る',
    filters:'絞り込み', location:'ロケーション', price:'価格（月額）', cpu:'CPU', ram:'メモリ', storage:'ストレージ', traffic:'トラフィック', tags:'タグ',
    virt:'仮想化', cpuModel:'CPU モデル', disk:'ディスク種別', port:'ポート速度', inStockOnly:'在庫ありのみ', clearAll:'クリア', results:'件',
    sortBy:'並び替え', priceAsc:'価格：安い順', priceDesc:'価格：高い順', hot:'人気順', newest:'新着順', region:'地域順',
    cardView:'カード', listView:'リスト', searchPh:'商品・プロバイダ・地域を検索…', noResults:'条件に合う商品がありません', noResultsHint:'キーワードを変えるか、絞り込みをクリアしてください。',
    buy:'購入', outOfStock:'在庫なし', delisted:'販売終了', archiveSnapshot:'アーカイブ {d}', buyOutOfStock:'在庫なし', unknownStock:'在庫不明', needLoginStock:'ログイン必要', needVerifyStock:'認証必要', subscribe:'通知登録', subscribed:'登録済み',
    details:'詳細', compare:'比較', compareAdd:'比較に追加', compareRemove:'削除', clearCompare:'クリア', compareTitle:'商品比較', compareEmpty:'まだ選択されていません。2〜4件選んで比較してください。',
    perMonth:'/月', perYear:'/年', original:'元の価格', locations:'ロケーション', testIp:'テスト IP', views:'閲覧', clicks:'クリック', sourcePage:'ソースページ',
    email:'メール', password:'パスワード', name:'名前', telegram:'Telegram ユーザー名', loginTitle:'ログイン', registerTitle:'アカウント作成',
    googleLogin:'Google でログイン', turnstileNotConfigured:'管理者が人間認証を設定していないため、登録は現在できません', turnstileFailed:'人間認証に失敗しました',
    invalidCredentials:'ユーザー名/メールまたはパスワードが正しくありません', passwordTooShort:'パスワードは 8 文字以上', emailTaken:'このメールは既に登録されています', invalidEmail:'メールの形式が正しくありません', verifyEmailTitle:'メール認証', verificationCode:'認証コード', verifyCode:'認証する', resendCode:'コードを再送', codeSent:'認証コードを {email} に送信しました。15 分以内にご利用ください', codeExpired:'コードの有効期限が切れました。再送してください', invalidCode:'認証コードが正しくありません', emailNotConfigured:'メール送信が設定されていません。管理者にご連絡ください', emailSendFailed:'コードの送信に失敗しました。しばらくしてからお試しください', alreadyVerified:'このメールは既に認証済みです', emailNotVerified:'メールがまだ認証されていません。先に認証してください',
    needsContact:'先にアカウント画面で Telegram ユーザー名またはメールを確認してください', accountSaved:'保存しました', mySubscriptions:'購読中の商品', subscriptionManage:'サブスクリプション管理', notifications:'通知履歴',
    noSubscriptions:'購読中の商品はありません', contactHint:'再入荷通知はこちらの連絡先に届きます。',
    scrape:'プロバイダ取得', scrapeUrl:'プロバイダのサイト URL', scrapeStart:'取得開始', scrapePreview:'取得プレビュー', applyScrape:'カタログに保存', productsFound:'件の商品',
    noProductsFound:'商品を認識できませんでした。URL を確認するか手動で追加してください。', settings:'設定', stockInterval:'在庫再確認間隔（分、最小 1 分）', tgToken:'Telegram Bot Token',
    smtp:'SMTP 設定', google:'Google ワンクリックログイン', turnstile:'Cloudflare Turnstile', changePassword:'パスワード変更', currentPassword:'現在のパスワード', newPassword:'新しいパスワード', confirmPassword:'新しいパスワード（確認）', passwordChanged:'パスワードを変更しました', passwordMismatch:'新しいパスワードが一致しません', wrongCurrentPassword:'現在のパスワードが正しくありません', siteSettings:'サイト設定', siteName:'サイト名', siteLogo:'サイトロゴ', siteLogoHint:'ロゴ画像の URL。空欄にするとロゴを表示しません（既定 /logo.png）', bannerSettings:'バナー設定', navSettings:'ナビゲーション設定', tagSettings:'タグ設定', backupRestore:'バックアップと復元', systemInfo:'システム情報', downloadBackup:'バックアップをダウンロード', restoreBackup:'バックアップを復元', restoreConfirm:'復元すると現在のデータベースが置き換えられ、サーバーが再起動します。続行しますか？', restoreDone:'バックアップを復元しました。サーバーを再起動しています', enableBanner:'バナーを有効化', autoplay:'自動再生', carouselInterval:'切替間隔（秒）', slide:'スライド', bannerImage:'画像URL', bannerTitle:'タイトル', bannerLink:'リンク', bannerEmptyHint:'一覧が空の場合、内蔵バナー5枚を表示します。非表示にするには「バナーを有効化」をオフにしてください。', tagLibrary:'タグライブラリ', tagAdd:'タグを追加', tagOrphans:'未登録のタグ', tagOrphansHint:'これらのタグは商品で使われていますが、ライブラリ未登録です。追加すると商品編集で選択できるようになります。', tagAdopt:'ライブラリに追加', tagDeleteConfirm:'使用している商品とトピックから自動的に削除されます。削除しますか？', tagUsage:'{p}件の商品、{t}件のトピックが使用中', tagSyncDone:'同期しました：商品 {p}件、トピック {t}件', tagLibraryEmpty:'タグライブラリは空です。管理メニューのタグライブラリで先にタグを追加してください。', tagType:'種類', tagTypeNav:'ナビ連動', tagTypeCustom:'カスタム', tagFollowNav:'ナビタグに連動', tagSelectNav:'ナビタグを選択', tagNavBound:'連動中のナビ', tagFollowsNavNote:'このタグはナビタグに連動しています。名前の変更はナビ設定で行ってください', tagNavAlreadyBound:'このナビタグには既に連動タグがあります', tagGroupNav:'ナビ連動', tagGroupCustom:'カスタム', continent:'大陸', country:'国', region:'地域', tagUnclassified:'未分類', deleteSelected:'選択を削除', tagChipHint:'クリックで選択、もう一度クリックで解除；ダブルクリックで名前を変更', tagBatchDeleteConfirm:'選択した {n} 件のタグを削除しますか？使用している商品とトピックから自動的に削除されます。', tagBatchDeleteFailed:'{n} 件のタグの削除に失敗しました：{names}', tagTypeLocation:'ロケーション', tagNavHiddenNote:'ナビに連動するタグはここには表示されません。ナビゲーション設定で管理してください。', tagOrphanLocations:'未登録のロケーション', tagOrphanLocationsHint:'これらのロケーション名は商品で使われていますが、位置ライブラリに未登録です。追加すると商品編集で選択できるようになります。', locationInputPh:'ロケーションを入力、Enterで追加…', locationInputHint:'入力中に位置ライブラリと自動照合します。一致しなくても入力値のまま追加できます。', cardDisplay:'カード表示', cardDragHint:'ドラッグでカードのスペック行の順序を変更できます（価格と在庫の位置は固定です）', seconds:'秒', accountSecurity:'アカウント安全', notifySettings:'通知設定', loginSettings:'ログイン設定', users:'ユーザー', subscriptions:'購読', dbSize:'データベース容量', uptime:'稼働時間', selectBackupFile:'バックアップファイルを選択', restore:'復元', save:'保存', saved:'保存しました', edit:'編集', delete:'削除', add:'追加',
    confirmDelete:'本当に削除しますか？', stockCheckNow:'今すぐ在庫確認', scrapeJobs:'取得履歴', website:'サイト', logo:'ロゴ', description:'説明', company:'会社',
    founded:'設立年', rating:'評価', premium:'プレミアム', verified:'認証済み', stock:'在庫', actions:'操作', back:'戻る', loading:'読み込み中…',
    prev:'前へ', next:'次へ', page:'ページ', of:'/', loginRequired:'まずログインしてください', adminRequired:'管理者権限が必要です', goLogin:'ログインへ',
    productDetail:'商品詳細', providerProducts:'このプロバイダの商品', inStockCount:'在庫あり', foundedYear:'設立', companyLbl:'会社', ratingLbl:'評価',
    ramLbl:'メモリ', storageLbl:'ストレージ', trafficLbl:'トラフィック', unlimited:'無制限', ipv4Lbl:'IPv4', ipv6Lbl:'IPv6', ipLbl:'IP', archLbl:'アーキテクチャ', portLbl:'ポート', diskLbl:'ディスク種別',
    virtLbl:'仮想化', containerTypeLbl:'コンテナタイプ', cpuModelLbl:'CPU モデル', cpuLbl:'CPU', priceLbl:'価格', updatedAt:'最終在庫確認', buyNow:'今すぐ購入',
    home_desc:'格安 VPS セールと在庫リアルタイム監視', footer:'データは各社サイトと公開リストから取得。価格はプロバイダのページが正式です。',
    registerFirst:'アカウントがありませんか？', loginFirst:'アカウントをお持ちですか？', logoutOk:'ログアウトしました', welcome:'こんにちは', myAccount:'マイアカウント', saveAccount:'保存',
    adminProviders:'プロバイダ管理', adminProducts:'商品管理', adminSettings:'システム設定', adminScrape:'プロバイダ取得', adminJobs:'取得履歴', siteStats:'サイト統計', userManagement:'ユーザー管理', totalVisits:'総訪問数', uniqueVisitors:'ユニーク訪問者', todayVisits:'本日の訪問', retentionNote:'訪問記録は30日間保持され、期限切れは自動的に削除されます', byCountry:'地域別', byDay:'日別', recentVisits:'最近の訪問', clearStats:'統計をクリア', clearStatsConfirm:'すべての訪問統計をクリアしますか？', cleanExpired:'期限切れデータを削除', cleanExpiredConfirm:'30日以上前の訪問記録、期限切れセッション、古い取得履歴を削除しますか？', cleaned:'削除しました', noVisits:'訪問記録はまだありません', noUsers:'ユーザーはまだいません', view:'表示', backToList:'一覧に戻る', deleteUser:'ユーザーを削除', deleteUserConfirm:'このユーザーを削除しますか？購読も一緒に削除されます。', userDeleted:'ユーザーを削除しました', noNotifications:'通知はありません', registeredAt:'登録日時', subCount:'購読数', isAdmin:'管理者', yes:'はい', no:'いいえ', channel:'チャネル', message:'メッセージ',
    smtpHost:'SMTP ホスト', smtpPort:'ポート', smtpSecure:'SSL', smtpUser:'ユーザー名', smtpPass:'パスワード', smtpFrom:'送信元',
    googleClientId:'Google Client ID', googleClientSecret:'Google Client Secret', turnstileSiteKey:'Turnstile Site Key', turnstileSecretKey:'Turnstile Secret Key',
    applied:'保存しました', skippedDup:'件の重複をスキップ', newProvider:'新規プロバイダ', addProvider:'プロバイダ追加', addProduct:'商品追加',
    total:'合計', hotScore:'人気スコア', pendingConfig:'未設定', pendingLink:'先にボットへメッセージを送信', sent:'送信済み', failed:'送信失敗',
    selectLang:'言語', followSystem:'システムに従う', followSystemLang:'システムの言語に従う', theme:'テーマ', themeLight:'ライト', themeDark:'ダーク', currency:'通貨', searchSuggest:'候補', all:'すべて', min:'最小', max:'最大',
    status:'状態', createdAt:'作成日時', url:'URL', result:'結果', noJobs:'履歴はまだありません', editProduct:'商品を編集', editProvider:'プロバイダを編集',
    buyUrl:'購入 URL', sourceUrl:'ソース URL', featuredLbl:'注目', hotLbl:'人気スコア', slug:'スラッグ', required:'必須', optional:'任意',
    scrapeNote:'取得はヒューリスティックです。プロバイダによりレイアウトが異なるため、保存前に確認してください。',
    scrapeRules:'ルール庫', ruleName:'ルール名', ruleKind:'ルール種別', rulePriority:'優先度', ruleEnabled:'有効', ruleUrlPatterns:'URL 特徴（1行に1つ、含む場合に適用）', rulePagePatterns:'ページ特徴（1行に1つ、ページに含まれる場合に適用）', ruleSelectors:'セレクター（1行に1つ）', ruleOnlyWhenFew:'商品が少ない場合のみ実行', ruleHeadingTags:'見出しタグ', ruleAdd:'ルール追加', ruleEdit:'ルール編集', ruleFound:'検出', ruleSkipped:'スキップ', ruleApplied:'適用済み', ruleMoveUp:'上へ', ruleMoveDown:'下へ', ruleDeleteConfirm:'このルールを削除しますか？', ruleShared:'共有ルール', ruleProviderOnly:'専用ルール', ruleSaved:'ルールを保存しました', ruleDeleted:'ルールを削除しました',
    kindSelector:'セレクター', kindHeading:'見出し分割', kindLabelPrices:'ラベル価格', kindIconSpecs:'アイコン仕様', kindArchive:'アーカイブ代替', kindArchiveHistory:'アーカイブ履歴', kindTwinDedup:'重複除去', kindFourSpecs:'4項目判定',
    scrapeConfig:'取得設定', scrapeConfigEntry:'入口 URL', scrapeConfigExclude:'除外パス（1行に1つ）', scrapeConfigInclude:'対象パスのみ（1行に1つ、空=すべて）', scrapeConfigSitemap:'サイトマップでリンクを発見', scrapeConfigFollowLinks:'ページ内の同サイトリンクを辿る', scrapeConfigMaxPages:'最大ページ数', scrapeConfigMaxProducts:'最大商品数', scrapePrefer:'優先ルール', scrapeDisable:'無効化ルール', scrapeProviderRule:'専用ルール', scrapeConfigNoSaved:'設定は未保存です。初期値を使用中', scrapeConfigSaved:'設定を保存しました', scrapeConfigReset:'初期値に戻す', scrapeTest:'テスト取得', scrapeTestRun:'テスト取得を実行',
    ruleResults:'ルール別検出数', pageChecks:'ページ4項目判定', pageCheckIsProduct:'商品か', pageCheckProducts:'検出数', reviewList:'要確認（1項目不足）', reviewMissing:'不足',
    liveCount:'販売中', historyCount:'履歴', archiveStatus:'アーカイブ', scrapeConfigBtn:'取得設定', recheckNote:'1 分未満の値は 1 分に切り上げられます。',
    tgHint:'通知を受け取るには、購読者が先にボットへメッセージを送る必要があります。', smtpHint:'空欄の場合はメール通知を無効にします。',
    noProviders:'プロバイダはまだありません', noRanking:'ランキングデータはまだありません', backHome:'ホームへ戻る', notFound:'ページが見つかりません',
    navBudget:'お得', navPremium:'プレミアム', navPerformance:'高性能', navDedicated:'専用サーバー', navUnlock:'解除', navRoutes:'回線',
    navBudgetDesc:'月額 2 ドル以下のコスパ重視プラン。', navPremiumDesc:'高品質回線とハイエンドプラン。', navPerformanceDesc:'高性能 CPU と高速ディスクのプラン。',
    navDedicatedDesc:'専用サーバー製品。', navUnlockDesc:'動画配信の地域制限を解除できるプラン。', navRoutesDesc:'プレミアム回線（CN2・9929・BGP など）。',
    budgetPlans:'お得プラン', premiumPlans:'プレミアムプラン', hotProducts:'人気商品', myAlerts:'通知',
    homeEmpty:'表示できる商品はまだありません。ホームの注目欄は管理者が追加した実際の業者の商品のみを表示します。デフォルト業者の商品は全商品とカテゴリで確認できます。',
    domestic:'国内業者', overseas:'海外業者', regionUnset:'未設定', regionLabel:'所在地', defaultProvider:'デフォルト業者',
    tgContact:'Telegram 連絡先', contactUs:'お問い合わせ', cooperation:'提携', copyrightNotice:'著作権表示',
    footerContact:'フッター連絡先', footerEmail:'連絡先メール', footerTelegram:'連絡先 Telegram', contactNotPublic:'サイト運営者はまだ連絡先を公開していません',
    navTagsAdmin:'ナビタグ管理', navTagName:'タグ名', navTagMatch:'一致ルール', matchKeywords:'キーワード', matchTags:'タグ',
    moveUp:'上へ', moveDown:'下へ', navTagTitle:'ページタイトル', navTagDesc:'ページ紹介', addNavTag:'タグを追加',
    matchMode:'一致方法', matchByKeyword:'キーワード', matchByTag:'タグ', matchPrice:'価格帯', minPrice:'最低価格', maxPrice:'最高価格',
    quickLinks:'クイックリンク', about:'概要', footerDesc:'NodeAtlas は各社 VPS のセールと在庫を集め、最適でお得なサーバー探しをお手伝いします。',
    contactBody:'商品の掲載や情報の訂正を希望する業者の方は、サイト運営者までご連絡ください。訪問者の方からの不具合報告もこちらで受け付けています。',
    coopBody:'VPS 業者との提携を歓迎します。商品掲載、セール紹介、在庫監視の連携など。提携の際は業者名、サイト、提携内容を添えて運営者へご連絡ください。',
    copyrightBody:'掲載されている業者名・ロゴ・商品情報の著作権は各業者に帰属します。本サイトの内容は参考情報であり、価格と在庫は業者サイトが正式です。権利侵害を見つけた場合は運営者へご連絡ください。' , bindMethods:'ログイン方法の連携', bindGoogle:'Google を連携', bindTelegram:'Telegram を連携', bindAction:'連携', unbind:'連携解除', bound:'連携済み', notBound:'未連携', sendBindCode:'コードを送信', bindCodeSent:'連携用コードを {email} に送信しました。5 分間有効です', needBindCode:'先にメール認証コードを送信して入力してください', confirmBind:'連携を確認', confirmUnbind:'解除を確認', bindSuccess:'連携しました', unbindSuccess:'連携を解除しました', alreadyBound:'このログイン方法は連携済みです', alreadyBoundOther:'このアカウントは他のアカウントに連携済みです', notBoundError:'このログイン方法はまだ連携されていません', codeLocked:'認証コードの誤入力が多すぎます。新しいコードを送信してください', tgBindHint:'Telegram でボット {bot} にコード {code} を送信し、「連携を確認」を押してください', tgLoginHint:'Telegram でボット {bot} にコード {code} を送信し、「送信済み、ログイン」を押してください', tgNotConfigured:'管理者が Telegram Bot を設定していないため連携できません', telegramProofNotFound:'ボットがコードを受信していません。Telegram で送信してから確認してください', telegramProofInvalid:'Telegram コードが無効か期限切れです', telegramProofExpired:'Telegram コードの有効期限が切れました。再取得してください', googleNotBound:'この Google アカウントは連携解除済みです。再連携してからログインしてください', telegramNotBound:'この Telegram アカウントは連携されていません', bindHistory:'連携履歴', telegramLogin:'Telegram でログイン', tgSentLogin:'送信済み、ログイン', getTgCode:'Telegram コードを取得', loginId:'ユーザー名またはメール', username:'ユーザー名', usernameReadonly:'ユーザー名は変更できません', changeEmail:'メールを変更', newEmail:'新しいメール', sendCode:'コードを送信', codeTooFrequent:'コードの送信が頻繁すぎます。しばらくしてからお試しください', changeCodeSent:'認証コードを {email} に送信しました。5 分間有効です', needChangeCode:'先にコードを送信して入力してください', adminNoCode:'管理者は認証コードなしで変更できます', usernameTaken:'このユーザー名は既に使用されています', usernameRequired:'ユーザー名は必須です', invalidUsername:'ユーザー名に空白や @ は使えません。64文字以内で入力してください', emailChanged:'メールを変更しました', scrapeTestHint:'識別のみ実行し、保存はしません。確認後に設定を保存してください。', reviewSnippet:'抜粋', success:'成功', forgotPassword:'パスワードを忘れた', forgotHint:'ユーザー名またはメールを入力してください。登録メールにコードを送信します', resetCodeSent:'復旧コードを {email} に送信しました。5 分間有効です', resetPassword:'パスワードをリセット', passwordReset:'パスワードをリセットしました。新しいパスワードでログインしてください', accountNotFound:'アカウントが見つかりません', backToLogin:'ログインに戻る' },
  ko: { home:'홈', products:'상품', providers:'업체', ranking:'랭킹', admin:'관리', account:'계정', login:'로그인', register:'회원가입', logout:'로그아웃',
    heroTitle:'저렴한 VPS 특가와 실시간 재고 모니터링', heroSub:'각 VPS 업체의 재고를 실시간으로 모니터링하여 재입고를 놓치지 않습니다.',
    inStock:'재고 있는 상품', totalProviders:'업체 수', totalProducts:'전체 상품',
    featured:'추천 상품', recent:'최신 상품', viewAll:'전체 보기',
    filters:'필터', location:'지역', price:'가격(월)', cpu:'CPU', ram:'메모리', storage:'스토리지', traffic:'트래픽', tags:'태그',
    virt:'가상화', cpuModel:'CPU 모델', disk:'디스크 종류', port:'포트 속도', inStockOnly:'재고만 보기', clearAll:'초기화', results:'개 결과',
    sortBy:'정렬', priceAsc:'가격 낮은 순', priceDesc:'가격 높은 순', hot:'인기순', newest:'최신순', region:'지역순',
    cardView:'카드', listView:'목록', searchPh:'상품, 업체, 지역 검색…', noResults:'조건에 맞는 상품이 없습니다', noResultsHint:'키워드를 바꾸거나 필터를 초기화해 보세요.',
    buy:'구매', outOfStock:'품절', delisted:'판매 종료', archiveSnapshot:'아카이브 스냅샷 {d}', buyOutOfStock:'품절', unknownStock:'재고 알 수 없음', needLoginStock:'로그인 필요', needVerifyStock:'인증 필요', subscribe:'알림 구독', subscribed:'구독 중',
    details:'상세', compare:'비교', compareAdd:'비교에 추가', compareRemove:'제거', clearCompare:'지우기', compareTitle:'상품 비교', compareEmpty:'선택된 상품이 없습니다. 2~4개를 선택해 비교하세요.',
    perMonth:'/월', perYear:'/년', original:'원가', locations:'지역', testIp:'테스트 IP', views:'조회', clicks:'클릭', sourcePage:'원본 페이지',
    email:'이메일', password:'비밀번호', name:'이름', telegram:'Telegram 사용자 이름', loginTitle:'로그인', registerTitle:'계정 만들기',
    googleLogin:'Google로 로그인', turnstileNotConfigured:'관리자가 본인 인증을 설정하지 않아 현재 가입할 수 없습니다', turnstileFailed:'본인 인증에 실패했습니다',
    invalidCredentials:'사용자 이름/이메일 또는 비밀번호가 올바르지 않습니다', passwordTooShort:'비밀번호는 8자 이상이어야 합니다', emailTaken:'이미 등록된 이메일입니다', invalidEmail:'이메일 형식이 올바르지 않습니다', verifyEmailTitle:'이메일 인증', verificationCode:'인증 코드', verifyCode:'인증하기', resendCode:'코드 다시 보내기', codeSent:'인증 코드를 {email}로 보냈습니다. 15분 이내에 사용해 주세요', codeExpired:'코드가 만료되었습니다. 다시 보내 주세요', invalidCode:'인증 코드가 올바르지 않습니다', emailNotConfigured:'이메일 발송이 설정되지 않았습니다. 관리자에게 문의해 주세요', emailSendFailed:'코드 전송에 실패했습니다. 잠시 후 다시 시도해 주세요', alreadyVerified:'이 이메일은 이미 인증되었습니다', emailNotVerified:'이메일이 아직 인증되지 않았습니다. 먼저 인증해 주세요',
    needsContact:'먼저 계정 페이지에서 Telegram 사용자 이름 또는 이메일을 확인해 주세요', accountSaved:'저장했습니다', mySubscriptions:'내 구독', subscriptionManage:'구독 관리', notifications:'알림 기록',
    noSubscriptions:'구독 중인 상품이 없습니다', contactHint:'재입고 알림은 이곳의 연락처로 발송됩니다.',
    scrape:'업체 가져오기', scrapeUrl:'업체 웹사이트 주소', scrapeStart:'가져오기 시작', scrapePreview:'가져오기 미리보기', applyScrape:'카탈로그에 저장', productsFound:'개 상품',
    noProductsFound:'상품을 인식하지 못했습니다. URL을 확인하거나 수동으로 추가하세요.', settings:'설정', stockInterval:'재고 재확인 간격(분, 최소 1분)', tgToken:'Telegram Bot Token',
    smtp:'SMTP 설정', google:'Google 원클릭 로그인', turnstile:'Cloudflare Turnstile', changePassword:'비밀번호 변경', currentPassword:'현재 비밀번호', newPassword:'새 비밀번호', confirmPassword:'새 비밀번호 확인', passwordChanged:'비밀번호가 변경되었습니다', passwordMismatch:'새 비밀번호가 일치하지 않습니다', wrongCurrentPassword:'현재 비밀번호가 올바르지 않습니다', siteSettings:'사이트 설정', siteName:'사이트 이름', siteLogo:'사이트 로고', siteLogoHint:'로고 이미지 URL — 비워 두면 로고를 표시하지 않습니다(기본값 /logo.png)', bannerSettings:'배너 설정', navSettings:'네비게이션 설정', tagSettings:'태그 설정', backupRestore:'백업 및 복원', systemInfo:'시스템 정보', downloadBackup:'백업 다운로드', restoreBackup:'백업 복원', restoreConfirm:'복원하면 현재 데이터베이스가 교체되고 서버가 재시작됩니다. 계속하시겠습니까?', restoreDone:'백업이 복원되었습니다. 서버가 재시작되고 있습니다', enableBanner:'배너 사용', autoplay:'자동 재생', carouselInterval:'전환 간격(초)', slide:'슬라이드', bannerImage:'이미지 URL', bannerTitle:'제목', bannerLink:'링크', bannerEmptyHint:'목록이 비어 있으면 내장 배너 5개가 표시됩니다. 숨기려면 “배너 사용”을 끄세요.', tagLibrary:'태그 라이브러리', tagAdd:'태그 추가', tagOrphans:'라이브러리에 없는 태그', tagOrphansHint:'이 태그는 상품에서 사용 중이지만 라이브러리에 없습니다. 추가하면 상품 편집 시 선택할 수 있습니다.', tagAdopt:'라이브러리에 추가', tagDeleteConfirm:'사용하는 상품과 주제에서 자동으로 제거됩니다. 삭제하시겠습니까?', tagUsage:'상품 {p}개, 주제 {t}개에서 사용 중', tagSyncDone:'동기화됨: 상품 {p}개, 주제 {t}개', tagLibraryEmpty:'태그 라이브러리가 비어 있습니다. 관리 메뉴의 태그 라이브러리에서 먼저 태그를 추가하세요.', tagType:'유형', tagTypeNav:'내비게이션 연동', tagTypeCustom:'사용자 지정', tagFollowNav:'내비게이션 태그 연동', tagSelectNav:'내비게이션 태그 선택', tagNavBound:'연동된 내비게이션', tagFollowsNavNote:'이 태그는 내비게이션 태그를 따릅니다. 이름 변경은 내비게이션 설정에서 하세요', tagNavAlreadyBound:'이 내비게이션 태그에는 이미 연동 태그가 있습니다', tagGroupNav:'내비게이션 연동', tagGroupCustom:'사용자 지정', continent:'대륙', country:'국가', region:'지역', tagUnclassified:'미분류', deleteSelected:'선택 삭제', tagChipHint:'클릭하여 선택, 다시 클릭하여 해제; 더블클릭으로 이름 변경', tagBatchDeleteConfirm:'선택한 태그 {n}개를 삭제하시겠습니까? 사용하는 상품과 주제에서 자동으로 제거됩니다.', tagBatchDeleteFailed:'태그 {n}개 삭제 실패: {names}', tagTypeLocation:'위치', tagNavHiddenNote:'내비게이션을 따르는 태그는 여기에 표시되지 않습니다. 내비게이션 설정에서 관리하세요.', tagOrphanLocations:'라이브러리에 없는 위치', tagOrphanLocationsHint:'이 위치 이름은 상품에서 사용 중이지만 위치 라이브러리에 없습니다. 추가하면 상품 편집 시 선택할 수 있습니다.', locationInputPh:'위치를 입력하고 Enter를 눌러 추가…', locationInputHint:'입력하면 위치 라이브러리와 자동으로 일치합니다. 일치하지 않아도 입력한 값 그대로 추가할 수 있습니다.', cardDisplay:'카드 표시', cardDragHint:'드래그하여 카드 스펙 행 순서를 바꿀 수 있습니다(가격과 재고 위치는 고정)', seconds:'초', accountSecurity:'계정 보안', notifySettings:'알림 설정', loginSettings:'로그인 설정', users:'사용자', subscriptions:'구독', dbSize:'데이터베이스 크기', uptime:'가동 시간', selectBackupFile:'백업 파일 선택', restore:'복원', save:'저장', saved:'저장했습니다', edit:'편집', delete:'삭제', add:'추가',
    confirmDelete:'정말 삭제하시겠습니까?', stockCheckNow:'지금 재고 확인', scrapeJobs:'가져오기 기록', website:'웹사이트', logo:'로고', description:'설명', company:'회사',
    founded:'설립 연도', rating:'평점', premium:'프리미엄', verified:'인증됨', stock:'재고', actions:'작업', back:'뒤로', loading:'로딩 중…',
    prev:'이전', next:'다음', page:'페이지', of:'/', loginRequired:'먼저 로그인해 주세요', adminRequired:'관리자 권한이 필요합니다', goLogin:'로그인으로 이동',
    productDetail:'상품 상세', providerProducts:'이 업체의 상품', inStockCount:'재고 있음', foundedYear:'설립', companyLbl:'회사', ratingLbl:'평점',
    ramLbl:'메모리', storageLbl:'스토리지', trafficLbl:'트래픽', unlimited:'무제한', ipv4Lbl:'IPv4', ipv6Lbl:'IPv6', ipLbl:'IP', archLbl:'아키텍처', portLbl:'포트', diskLbl:'디스크 종류',
    virtLbl:'가상화', containerTypeLbl:'컨테이너 유형', cpuModelLbl:'CPU 모델', cpuLbl:'CPU', priceLbl:'가격', updatedAt:'마지막 재고 확인', buyNow:'지금 구매',
    home_desc:'저렴한 VPS 특가와 실시간 재고 모니터링', footer:'데이터는 업체 웹사이트와 공개 목록에서 가져옵니다. 가격은 업체 페이지가 기준입니다.',
    registerFirst:'계정이 없으신가요?', loginFirst:'이미 계정이 있으신가요?', logoutOk:'로그아웃했습니다', welcome:'안녕하세요', myAccount:'내 계정', saveAccount:'계정 저장',
    adminProviders:'업체 관리', adminProducts:'상품 관리', adminSettings:'시스템 설정', adminScrape:'업체 가져오기', adminJobs:'가져오기 기록', siteStats:'사이트 통계', userManagement:'사용자 관리', totalVisits:'총 방문 수', uniqueVisitors:'순 방문자', todayVisits:'오늘 방문', retentionNote:'방문 기록은 30일간 보관되며 만료 시 자동 삭제됩니다', byCountry:'지역별', byDay:'날짜별', recentVisits:'최근 방문', clearStats:'통계 삭제', clearStatsConfirm:'모든 방문 통계를 삭제하시겠습니까?', cleanExpired:'만료 데이터 정리', cleanExpiredConfirm:'30일 이상 된 방문 기록, 만료된 세션, 오래된 가져오기 기록을 삭제하시겠습니까?', cleaned:'정리했습니다', noVisits:'방문 기록이 아직 없습니다', noUsers:'사용자가 아직 없습니다', view:'보기', backToList:'목록으로 돌아가기', deleteUser:'사용자 삭제', deleteUserConfirm:'이 사용자를 삭제하시겠습니까? 구독도 함께 삭제됩니다.', userDeleted:'사용자가 삭제되었습니다', noNotifications:'알림이 없습니다', registeredAt:'가입일', subCount:'구독 수', isAdmin:'관리자', yes:'예', no:'아니요', channel:'채널', message:'메시지',
    smtpHost:'SMTP 호스트', smtpPort:'포트', smtpSecure:'SSL', smtpUser:'사용자 이름', smtpPass:'비밀번호', smtpFrom:'발신 주소',
    googleClientId:'Google Client ID', googleClientSecret:'Google Client Secret', turnstileSiteKey:'Turnstile Site Key', turnstileSecretKey:'Turnstile Secret Key',
    applied:'저장했습니다', skippedDup:'개 중복 건너뜀', newProvider:'새 업체', addProvider:'업체 추가', addProduct:'상품 추가',
    total:'합계', hotScore:'인기 점수', pendingConfig:'미설정', pendingLink:'먼저 봇에 메시지 보내기', sent:'발송됨', failed:'발송 실패',
    selectLang:'언어', followSystem:'시스템 따르기', followSystemLang:'시스템 언어 따르기', theme:'테마', themeLight:'라이트', themeDark:'다크', currency:'통화', searchSuggest:'제안', all:'전체', min:'최소', max:'최대',
    status:'상태', createdAt:'생성일', url:'URL', result:'결과', noJobs:'기록이 아직 없습니다', editProduct:'상품 편집', editProvider:'업체 편집',
    buyUrl:'구매 URL', sourceUrl:'원본 URL', featuredLbl:'추천', hotLbl:'인기 점수', slug:'슬러그', required:'필수', optional:'선택',
    scrapeNote:'가져오기는 휴리스틱 방식입니다. 업체마다 레이아웃이 다르므로 저장 전에 확인하세요.',
    scrapeRules:'규칙 라이브러리', ruleName:'규칙 이름', ruleKind:'규칙 유형', rulePriority:'우선순위', ruleEnabled:'사용', ruleUrlPatterns:'URL 특징(한 줄에 하나, 포함 시 적용)', rulePagePatterns:'페이지 특징(한 줄에 하나, 페이지에 포함 시 적용)', ruleSelectors:'선택자(한 줄에 하나)', ruleOnlyWhenFew:'상품이 적을 때만 실행', ruleHeadingTags:'제목 태그', ruleAdd:'규칙 추가', ruleEdit:'규칙 편집', ruleFound:'발견', ruleSkipped:'건너뜀', ruleApplied:'적용됨', ruleMoveUp:'위로', ruleMoveDown:'아래로', ruleDeleteConfirm:'이 규칙을 삭제할까요?', ruleShared:'공유 규칙', ruleProviderOnly:'업체 전용 규칙', ruleSaved:'규칙이 저장되었습니다', ruleDeleted:'규칙이 삭제되었습니다',
    kindSelector:'선택자', kindHeading:'제목 구분', kindLabelPrices:'레이블 가격', kindIconSpecs:'아이콘 스펙', kindArchive:'아카이브 대체', kindArchiveHistory:'아카이브 기록', kindTwinDedup:'중복 제거', kindFourSpecs:'4개 항목',
    scrapeConfig:'가져오기 설정', scrapeConfigEntry:'진입 URL', scrapeConfigExclude:'제외 경로(한 줄에 하나)', scrapeConfigInclude:'포함 경로만(한 줄에 하나, 비어 있으면 전체)', scrapeConfigSitemap:'사이트맵으로 링크 찾기', scrapeConfigFollowLinks:'페이지 내 동일 사이트 링크 따라가기', scrapeConfigMaxPages:'최대 페이지', scrapeConfigMaxProducts:'최대 상품', scrapePrefer:'우선 규칙', scrapeDisable:'비활성화 규칙', scrapeProviderRule:'업체 전용 규칙', scrapeConfigNoSaved:'저장된 설정이 없습니다. 기본값을 사용 중입니다', scrapeConfigSaved:'설정이 저장되었습니다', scrapeConfigReset:'기본값으로 복원', scrapeTest:'테스트 가져오기', scrapeTestRun:'테스트 가져오기 실행',
    ruleResults:'규칙별 발견 수', pageChecks:'페이지 4개 항목 판정', pageCheckIsProduct:'상품 여부', pageCheckProducts:'발견 수', reviewList:'검토 필요(항목 1개 부족)', reviewMissing:'부족',
    liveCount:'판매 중', historyCount:'기록', archiveStatus:'아카이브', scrapeConfigBtn:'가져오기 설정', recheckNote:'1분 미만의 값은 1분으로 조정됩니다.',
    tgHint:'알림을 받으려면 구독자가 먼저 봇에 메시지를 보내야 합니다.', smtpHint:'비워 두면 이메일 알림이 비활성화됩니다.',
    noProviders:'업체가 아직 없습니다', noRanking:'랭킹 데이터가 아직 없습니다', backHome:'홈으로 돌아가기', notFound:'페이지를 찾을 수 없습니다',
    navBudget:'실속', navPremium:'프리미엄', navPerformance:'성능', navDedicated:'전용 서버', navUnlock:'해제', navRoutes:'회선',
    navBudgetDesc:'월 2달러 이하의 가성비 요금제.', navPremiumDesc:'프리미엄 회선과 고급 요금제.', navPerformanceDesc:'강력한 CPU와 빠른 디스크의 고성능 요금제.',
    navDedicatedDesc:'전용 서버 상품.', navUnlockDesc:'스트리밍 지역 제한을 해제할 수 있는 요금제.', navRoutesDesc:'프리미엄 회선(CN2, 9929, BGP 등).',
    budgetPlans:'실속 요금제', premiumPlans:'프리미엄 요금제', hotProducts:'인기 상품', myAlerts:'내 알림',
    homeEmpty:'표시할 상품이 아직 없습니다. 홈 섹션은 관리자가 추가한 실제 업체의 상품만 표시합니다. 기본 업체 상품은 전체 상품과 카테고리에서 확인할 수 있습니다.',
    domestic:'국내 업체', overseas:'해외 업체', regionUnset:'미설정', regionLabel:'지역', defaultProvider:'기본 업체',
    tgContact:'Telegram 연락처', contactUs:'문의하기', cooperation:'협력', copyrightNotice:'저작권 고지',
    footerContact:'푸터 연락처', footerEmail:'연락 이메일', footerTelegram:'연락 Telegram', contactNotPublic:'사이트 운영자가 아직 연락처를 공개하지 않았습니다',
    navTagsAdmin:'탐색 태그 관리', navTagName:'태그 이름', navTagMatch:'매칭 규칙', matchKeywords:'키워드', matchTags:'태그',
    moveUp:'위로', moveDown:'아래로', navTagTitle:'페이지 제목', navTagDesc:'페이지 설명', addNavTag:'태그 추가',
    matchMode:'매칭 방식', matchByKeyword:'키워드', matchByTag:'태그', matchPrice:'가격 범위', minPrice:'최저가', maxPrice:'최고가',
    quickLinks:'빠른 링크', about:'소개', footerDesc:'NodeAtlas는 전 세계 VPS 업체의 특가와 실시간 재고를 모아 알맞고 저렴한 서버를 빠르게 찾을 수 있게 합니다.',
    contactBody:'상품 등록이나 정보 수정을 원하는 업체는 사이트 운영자에게 연락해 주세요. 방문자의 문제 신고도 아래 연락처로 받습니다.',
    coopBody:'VPS 업체와의 협력을 환영합니다. 상품 등록, 프로모션 소개, 재고 모니터링 연동 등. 협력 시 업체명, 웹사이트, 협력 방식을 알려 주세요.',
    copyrightBody:'게재된 업체명, 로고, 상품 정보의 저작권은 각 업체에 있습니다. 본 사이트 내용은 참고용이며 가격과 재고는 업체 웹사이트가 기준입니다. 권리 침해를 발견하면 운영자에게 연락해 주세요.' , bindMethods:'로그인 방법 연결', bindGoogle:'Google 연결', bindTelegram:'Telegram 연결', bindAction:'연결', unbind:'연결 해제', bound:'연결됨', notBound:'연결 안 됨', sendBindCode:'코드 보내기', bindCodeSent:'연결 코드를 {email}로 보냈습니다. 5분간 유효합니다', needBindCode:'먼저 이메일 인증 코드를 보내고 입력하세요', confirmBind:'연결 확인', confirmUnbind:'연결 해제 확인', bindSuccess:'연결되었습니다', unbindSuccess:'연결이 해제되었습니다', alreadyBound:'이 로그인 방법은 이미 연결되어 있습니다', alreadyBoundOther:'이 계정은 이미 다른 계정에 연결되어 있습니다', notBoundError:'이 로그인 방법은 아직 연결되어 있지 않습니다', codeLocked:'인증 코드 오류가 너무 많습니다. 새 코드를 요청하세요', tgBindHint:'Telegram에서 봇 {bot}에게 코드 {code}를 보내고 “연결 확인”을 누르세요', tgLoginHint:'Telegram에서 봇 {bot}에게 코드 {code}를 보내고 “보냈습니다. 로그인”을 누르세요', tgNotConfigured:'관리자가 Telegram 봇을 설정하지 않아 연결할 수 없습니다', telegramProofNotFound:'봇이 코드를 아직 받지 못했습니다. Telegram에서 먼저 보내고 확인하세요', telegramProofInvalid:'Telegram 코드가 유효하지 않거나 만료되었습니다', telegramProofExpired:'Telegram 코드가 만료되었습니다. 다시 요청하세요', googleNotBound:'이 Google 계정은 연결이 해제되었습니다. 다시 연결한 후 로그인하세요', telegramNotBound:'이 Telegram 계정은 연결되어 있지 않습니다', bindHistory:'연결 기록', telegramLogin:'Telegram으로 로그인', tgSentLogin:'보냈습니다. 로그인', getTgCode:'Telegram 코드 받기', loginId:'사용자 이름 또는 이메일', username:'사용자 이름', usernameReadonly:'사용자 이름은 변경할 수 없습니다', changeEmail:'이메일 변경', newEmail:'새 이메일', sendCode:'코드 보내기', codeTooFrequent:'코드를 너무 자주 보냈습니다. 잠시 후 다시 시도해 주세요', changeCodeSent:'인증 코드를 {email}로 보냈습니다. 5분간 유효합니다', needChangeCode:'먼저 코드를 보내고 입력해 주세요', adminNoCode:'관리자는 인증 코드 없이 변경할 수 있습니다', usernameTaken:'이미 사용 중인 사용자 이름입니다', usernameRequired:'사용자 이름은 필수입니다', invalidUsername:'사용자 이름에는 공백이나 @를 사용할 수 없으며 64자를 초과할 수 없습니다', emailChanged:'이메일이 변경되었습니다', scrapeTestHint:'식별만 실행하고 저장하지 않습니다. 확인 후 설정을 저장하세요.', reviewSnippet:'발췌', success:'성공', forgotPassword:'비밀번호 찾기', forgotHint:'사용자 이름 또는 이메일을 입력하세요. 등록된 이메일로 코드를 보내드립니다', resetCodeSent:'복구 코드를 {email}로 보냈습니다. 5분간 유효합니다', resetPassword:'비밀번호 재설정', passwordReset:'비밀번호가 재설정되었습니다. 새 비밀번호로 로그인하세요', accountNotFound:'계정을 찾을 수 없습니다', backToLogin:'로그인으로 돌아가기' },
  ru: { home:'Главная', products:'Товары', providers:'Провайдеры', ranking:'Рейтинг', admin:'Админ', account:'Аккаунт', login:'Войти', register:'Регистрация', logout:'Выйти',
    heroTitle:'Дешёвые VPS и мониторинг наличия в реальном времени', heroSub:'Отслеживаем наличие VPS у провайдеров в реальном времени — не пропустите пополнение.',
    inStock:'Товаров в наличии', totalProviders:'Всего провайдеров', totalProducts:'Всего товаров',
    featured:'Рекомендуемые', recent:'Новые товары', viewAll:'Смотреть все',
    filters:'Фильтры', location:'Локация', price:'Цена (в месяц)', cpu:'CPU', ram:'ОЗУ', storage:'Диск', traffic:'Трафик', tags:'Теги',
    virt:'Виртуализация', cpuModel:'Модель CPU', disk:'Тип диска', port:'Скорость порта', inStockOnly:'Только в наличии', clearAll:'Сбросить', results:'результатов',
    sortBy:'Сортировка', priceAsc:'Цена: по возрастанию', priceDesc:'Цена: по убыванию', hot:'По популярности', newest:'Сначала новые', region:'По региону',
    cardView:'Карточки', listView:'Список', searchPh:'Поиск товаров, провайдеров, локаций…', noResults:'По вашим фильтрам ничего не найдено', noResultsHint:'Попробуйте другой запрос или сбросьте фильтры.',
    buy:'Купить', outOfStock:'Нет в наличии', delisted:'Снято с продажи', archiveSnapshot:'Архивный снимок {d}', buyOutOfStock:'Нет в наличии', unknownStock:'Наличие неизвестно', needLoginStock:'Нужен вход', needVerifyStock:'Нужна проверка', subscribe:'Подписаться', subscribed:'Подписка оформлена',
    details:'Подробнее', compare:'Сравнить', compareAdd:'В сравнение', compareRemove:'Убрать', clearCompare:'Очистить', compareTitle:'Сравнение товаров', compareEmpty:'Ничего не выбрано. Отметьте 2–4 товара для сравнения.',
    perMonth:'/мес', perYear:'/год', original:'Исходная цена', locations:'Локации', testIp:'Тестовый IP', views:'просмотров', clicks:'кликов', sourcePage:'Страница источника',
    email:'Email', password:'Пароль', name:'Имя', telegram:'Имя в Telegram', loginTitle:'Вход', registerTitle:'Создать аккаунт',
    googleLogin:'Войти через Google', turnstileNotConfigured:'Администратор не настроил проверку, регистрация временно недоступна', turnstileFailed:'Проверка не пройдена',
    invalidCredentials:'Неверное имя пользователя/email или пароль', passwordTooShort:'Пароль — минимум 8 символов', emailTaken:'Этот email уже зарегистрирован', invalidEmail:'Неверный формат email', verifyEmailTitle:'Подтверждение email', verificationCode:'Код подтверждения', verifyCode:'Подтвердить', resendCode:'Отправить код повторно', codeSent:'Код подтверждения отправлен на {email}, действует 15 минут', codeExpired:'Срок действия кода истёк, отправьте новый', invalidCode:'Неверный код подтверждения', emailNotConfigured:'Отправка email не настроена, обратитесь к администратору', emailSendFailed:'Не удалось отправить код, попробуйте позже', alreadyVerified:'Этот email уже подтверждён', emailNotVerified:'Email ещё не подтверждён, сначала подтвердите его',
    needsContact:'Сначала укажите имя в Telegram или подтвердите email на странице аккаунта', accountSaved:'Сохранено', mySubscriptions:'Мои подписки', subscriptionManage:'Управление подписками', notifications:'Журнал уведомлений',
    noSubscriptions:'Подписок пока нет', contactHint:'Уведомления о пополнении будут приходить на указанные здесь контакты.',
    scrape:'Собрать провайдера', scrapeUrl:'Адрес сайта провайдера', scrapeStart:'Начать сбор', scrapePreview:'Предпросмотр', applyScrape:'Сохранить в каталог', productsFound:'товаров',
    noProductsFound:'Товары не распознаны. Проверьте URL или добавьте товары вручную.', settings:'Настройки', stockInterval:'Интервал проверки наличия (мин, мин. 1)', tgToken:'Telegram Bot Token',
    smtp:'Настройки SMTP', google:'Вход через Google', turnstile:'Cloudflare Turnstile', changePassword:'Сменить пароль', currentPassword:'Текущий пароль', newPassword:'Новый пароль', confirmPassword:'Подтвердите новый пароль', passwordChanged:'Пароль изменён', passwordMismatch:'Новые пароли не совпадают', wrongCurrentPassword:'Неверный текущий пароль', siteSettings:'Настройки сайта', siteName:'Название сайта', siteLogo:'Логотип сайта', siteLogoHint:'URL изображения логотипа — оставьте пустым, чтобы скрыть логотип (по умолчанию /logo.png)', bannerSettings:'Настройки баннера', navSettings:'Настройки навигации', tagSettings:'Настройки тегов', backupRestore:'Резервное копирование', systemInfo:'Сведения о системе', downloadBackup:'Скачать резервную копию', restoreBackup:'Восстановить из копии', restoreConfirm:'Восстановление заменит текущую базу данных и перезапустит сервер. Продолжить?', restoreDone:'Резервная копия восстановлена, сервер перезапускается', enableBanner:'Включить баннер', autoplay:'Автовоспроизведение', carouselInterval:'Интервал смены (сек)', slide:'Слайд', bannerImage:'URL изображения', bannerTitle:'Заголовок', bannerLink:'Ссылка', bannerEmptyHint:'Если список пуст, показываются 5 встроенных баннеров. Чтобы скрыть карусель, отключите «Включить баннер».', tagLibrary:'Библиотека тегов', tagAdd:'Добавить тег', tagOrphans:'Теги вне библиотеки', tagOrphansHint:'Эти теги используются товарами, но их нет в библиотеке. Добавьте их, чтобы их можно было выбирать при редактировании товаров.', tagAdopt:'В библиотеку', tagDeleteConfirm:'Тег будет автоматически удалён из товаров и тем, где он используется. Удалить?', tagUsage:'Используется: товаров — {p}, тем — {t}', tagSyncDone:'Синхронизировано: товаров — {p}, тем — {t}', tagLibraryEmpty:'Библиотека тегов пуста. Сначала добавьте теги в «Библиотеке тегов» в меню администратора.', tagType:'Тип', tagTypeNav:'Следует за навигацией', tagTypeCustom:'Свой', tagFollowNav:'Привязка к тегу навигации', tagSelectNav:'Выбрать тег навигации', tagNavBound:'Привязан к навигации', tagFollowsNavNote:'Этот тег следует за тегом навигации; переименуйте его в настройках навигации', tagNavAlreadyBound:'У этого тега навигации уже есть связанный тег', tagGroupNav:'Следует за навигацией', tagGroupCustom:'Свой', continent:'Континент', country:'Страна', region:'Регион', tagUnclassified:'Без категории', deleteSelected:'Удалить выбранные', tagChipHint:'Щёлкните, чтобы выбрать, ещё раз — чтобы снять выбор; двойной щелчок переименовывает', tagBatchDeleteConfirm:'Удалить выбранные теги ({n})? Они будут автоматически удалены из товаров и тем, где используются.', tagBatchDeleteFailed:'Не удалось удалить теги ({n}): {names}', tagTypeLocation:'Локация', tagNavHiddenNote:'Теги, следующие за навигацией, здесь не показаны; управляйте ими в настройках навигации.', tagOrphanLocations:'Локации вне библиотеки', tagOrphanLocationsHint:'Эти названия локаций используются товарами, но их нет в библиотеке локаций. Добавьте их, чтобы их можно было выбирать при редактировании товаров.', locationInputPh:'Введите локацию, Enter — добавить…', locationInputHint:'При вводе автоматически подбираются совпадения из библиотеки; несовпавшее значение всё равно можно добавить как есть.', cardDisplay:'Отображение карточек', cardDragHint:'Перетаскивайте, чтобы изменить порядок строк характеристик карточки (цена и наличие остаются на месте)', seconds:'сек', accountSecurity:'Безопасность учётной записи', notifySettings:'Настройки уведомлений', loginSettings:'Настройки входа', users:'Пользователи', subscriptions:'Подписки', dbSize:'Размер базы данных', uptime:'Время работы', selectBackupFile:'Выберите файл резервной копии', restore:'Восстановить', save:'Сохранить', saved:'Сохранено', edit:'Изменить', delete:'Удалить', add:'Добавить',
    confirmDelete:'Точно удалить?', stockCheckNow:'Проверить наличие сейчас', scrapeJobs:'Журнал сбора', website:'Сайт', logo:'Логотип', description:'Описание', company:'Компания',
    founded:'Основан', rating:'Рейтинг', premium:'Премиум', verified:'Проверен', stock:'Наличие', actions:'Действия', back:'Назад', loading:'Загрузка…',
    prev:'Назад', next:'Вперёд', page:'Страница', of:'из', loginRequired:'Сначала войдите', adminRequired:'Требуются права администратора', goLogin:'К входу',
    productDetail:'Детали товара', providerProducts:'Товары этого провайдера', inStockCount:'В наличии', foundedYear:'Основан', companyLbl:'Компания', ratingLbl:'Рейтинг',
    ramLbl:'ОЗУ', storageLbl:'Диск', trafficLbl:'Трафик', unlimited:'Безлимит', ipv4Lbl:'IPv4', ipv6Lbl:'IPv6', ipLbl:'IP', archLbl:'Архитектура', portLbl:'Порт', diskLbl:'Тип диска',
    virtLbl:'Виртуализация', containerTypeLbl:'Тип контейнера', cpuModelLbl:'Модель CPU', cpuLbl:'CPU', priceLbl:'Цена', updatedAt:'Последняя проверка', buyNow:'Купить сейчас',
    home_desc:'Дешёвые VPS и мониторинг наличия в реальном времени', footer:'Данные — с сайтов провайдеров и открытых списков; цены уточняйте на странице провайдера.',
    registerFirst:'Нет аккаунта?', loginFirst:'Уже есть аккаунт?', logoutOk:'Вы вышли', welcome:'Здравствуйте', myAccount:'Мой аккаунт', saveAccount:'Сохранить аккаунт',
    adminProviders:'Провайдеры', adminProducts:'Товары', adminSettings:'Настройки', adminScrape:'Собрать провайдера', adminJobs:'Журнал сбора', siteStats:'Статистика сайта', userManagement:'Управление пользователями', totalVisits:'Всего визитов', uniqueVisitors:'Уникальные посетители', todayVisits:'Визитов сегодня', retentionNote:'Записи о визитах хранятся 30 дней и автоматически удаляются по истечении срока', byCountry:'По странам', byDay:'По дням', recentVisits:'Последние визиты', clearStats:'Очистить статистику', clearStatsConfirm:'Очистить всю статистику визитов?', cleanExpired:'Удалить устаревшие данные', cleanExpiredConfirm:'Удалить записи о визитах старше 30 дней, истёкшие сессии и старые журналы сбора?', cleaned:'Очищено', noVisits:'Записей о визитах пока нет', noUsers:'Пользователей пока нет', view:'Просмотр', backToList:'Назад к списку', deleteUser:'Удалить пользователя', deleteUserConfirm:'Удалить этого пользователя? Его подписки также будут удалены.', userDeleted:'Пользователь удалён', noNotifications:'Нет уведомлений', registeredAt:'Дата регистрации', subCount:'Подписки', isAdmin:'Администратор', yes:'Да', no:'Нет', channel:'Канал', message:'Сообщение',
    smtpHost:'SMTP-сервер', smtpPort:'Порт', smtpSecure:'SSL', smtpUser:'Имя пользователя', smtpPass:'Пароль', smtpFrom:'Отправитель',
    googleClientId:'Google Client ID', googleClientSecret:'Google Client Secret', turnstileSiteKey:'Turnstile Site Key', turnstileSecretKey:'Turnstile Secret Key',
    applied:'Сохранено', skippedDup:'дубликатов пропущено', newProvider:'Новый провайдер', addProvider:'Добавить провайдера', addProduct:'Добавить товар',
    total:'Всего', hotScore:'Популярность', pendingConfig:'Не настроено', pendingLink:'Сначала напишите боту', sent:'Отправлено', failed:'Ошибка отправки',
    selectLang:'Язык', followSystem:'Как в системе', followSystemLang:'Язык системы', theme:'Тема', themeLight:'Светлая', themeDark:'Тёмная', currency:'Валюта', searchSuggest:'Подсказки', all:'Все', min:'Мин.', max:'Макс.',
    status:'Статус', createdAt:'Создано', url:'URL', result:'Результат', noJobs:'Записей пока нет', editProduct:'Изменить товар', editProvider:'Изменить провайдера',
    buyUrl:'Ссылка покупки', sourceUrl:'Ссылка источника', featuredLbl:'Рекомендуемый', hotLbl:'Популярность', slug:'Slug', required:'Обязательно', optional:'Необязательно',
    scrapeNote:'Сбор эвристический — макеты у провайдеров разные, проверьте результат перед сохранением.',
    scrapeRules:'Библиотека правил', ruleName:'Название правила', ruleKind:'Тип правила', rulePriority:'Приоритет', ruleEnabled:'Включено', ruleUrlPatterns:'Признаки URL (по одному в строке, применяется при совпадении)', rulePagePatterns:'Признаки страницы (по одному в строке, применяется если страница содержит их)', ruleSelectors:'Селекторы (по одному в строке)', ruleOnlyWhenFew:'Запускать, только если найдено мало товаров', ruleHeadingTags:'Теги заголовков', ruleAdd:'Добавить правило', ruleEdit:'Редактировать правило', ruleFound:'Найдено', ruleSkipped:'Пропущено', ruleApplied:'Применено', ruleMoveUp:'Вверх', ruleMoveDown:'Вниз', ruleDeleteConfirm:'Удалить это правило?', ruleShared:'Общее правило', ruleProviderOnly:'Правило провайдера', ruleSaved:'Правило сохранено', ruleDeleted:'Правило удалено',
    kindSelector:'Селектор', kindHeading:'Разделы по заголовкам', kindLabelPrices:'Цены-метки', kindIconSpecs:'Спецификации по иконкам', kindArchive:'Архивный запасной вариант', kindArchiveHistory:'Архивная история', kindTwinDedup:'Удаление дублей', kindFourSpecs:'Четыре параметра',
    scrapeConfig:'Настройки сбора', scrapeConfigEntry:'Начальный URL', scrapeConfigExclude:'Исключить пути (по одному в строке)', scrapeConfigInclude:'Только эти пути (по одному в строке, пусто = все)', scrapeConfigSitemap:'Искать ссылки через sitemap', scrapeConfigFollowLinks:'Следовать по ссылкам внутри сайта', scrapeConfigMaxPages:'Макс. страниц', scrapeConfigMaxProducts:'Макс. товаров', scrapePrefer:'Предпочтительные правила', scrapeDisable:'Отключённые правила', scrapeProviderRule:'Правило провайдера', scrapeConfigNoSaved:'Настройки ещё не сохранены — используются значения по умолчанию', scrapeConfigSaved:'Настройки сохранены', scrapeConfigReset:'Сбросить к значениям по умолчанию', scrapeTest:'Тестовый сбор', scrapeTestRun:'Запустить тестовый сбор',
    ruleResults:'Результаты по правилам', pageChecks:'Проверка страниц по 4 параметрам', pageCheckIsProduct:'Товар?', pageCheckProducts:'Найдено', reviewList:'На проверку (не хватает одного параметра)', reviewMissing:'Не хватает',
    liveCount:'В продаже', historyCount:'История', archiveStatus:'Архив', scrapeConfigBtn:'Настройки сбора', recheckNote:'Значения меньше 1 минуты округляются до 1 минуты.',
    tgHint:'Чтобы получать уведомления, подписчик должен сначала написать боту.', smtpHint:'Оставьте пустым, чтобы отключить email-уведомления.',
    noProviders:'Провайдеров пока нет', noRanking:'Данных рейтинга пока нет', backHome:'На главную', notFound:'Страница не найдена',
    navBudget:'Выгодные', navPremium:'Премиум', navPerformance:'Производительность', navDedicated:'Выделенные', navUnlock:'Разблокировка', navRoutes:'Маршруты',
    navBudgetDesc:'Выгодные тарифы до $2 в месяц.', navPremiumDesc:'Премиальные маршруты и тарифы.', navPerformanceDesc:'Мощные CPU и быстрые диски.',
    navDedicatedDesc:'Выделенные серверы.', navUnlockDesc:'Тарифы с разблокировкой стриминговых сервисов.', navRoutesDesc:'Премиальные маршруты (CN2, 9929, BGP и др.).',
    budgetPlans:'Выгодные тарифы', premiumPlans:'Премиум-тарифы', hotProducts:'Популярное', myAlerts:'Мои уведомления',
    homeEmpty:'Пока нечего показать. На главной отображаются только товары реальных провайдеров, добавленных администратором; товары провайдеров по умолчанию — в общем каталоге и категориях.',
    domestic:'Внутри страны', overseas:'Зарубежные', regionUnset:'Не задано', regionLabel:'Регион', defaultProvider:'Провайдер по умолчанию',
    tgContact:'Контакт в Telegram', contactUs:'Связаться с нами', cooperation:'Сотрудничество', copyrightNotice:'Авторские права',
    footerContact:'Контакты в подвале', footerEmail:'Контактный email', footerTelegram:'Контакт в Telegram', contactNotPublic:'Владелец сайта пока не опубликовал контакты',
    navTagsAdmin:'Управление вкладками', navTagName:'Название вкладки', navTagMatch:'Правила совпадения', matchKeywords:'Ключевые слова', matchTags:'Теги',
    moveUp:'Вверх', moveDown:'Вниз', navTagTitle:'Заголовок страницы', navTagDesc:'Описание страницы', addNavTag:'Добавить вкладку',
    matchMode:'Совпадение по', matchByKeyword:'Ключевым словам', matchByTag:'Тегам', matchPrice:'Диапазон цен', minPrice:'Мин. цена', maxPrice:'Макс. цена',
    quickLinks:'Быстрые ссылки', about:'О нас', footerDesc:'NodeAtlas собирает предложения VPS и наличие у провайдеров со всего мира, помогая быстро найти подходящий сервер по хорошей цене.',
    contactBody:'Провайдеры, желающие разместить товары или исправить информацию, могут связаться с владельцем сайта; посетители также могут сообщать о проблемах по контактам ниже.',
    coopBody:'Мы открыты для сотрудничества с VPS-провайдерами: размещение товаров, продвижение акций, интеграция мониторинга наличия. Напишите владельцу сайта, указав название провайдера, сайт и формат сотрудничества.',
    copyrightBody:'Названия провайдеров, логотипы и информация о товарах принадлежат их владельцам. Материалы сайта — справочные; цены и наличие уточняйте на сайте провайдера. О нарушениях сообщайте владельцу сайта.' , bindMethods:'Привязка способов входа', bindGoogle:'Привязать Google', bindTelegram:'Привязать Telegram', bindAction:'Привязка', unbind:'Отвязать', bound:'Привязано', notBound:'Не привязано', sendBindCode:'Отправить код', bindCodeSent:'Код привязки отправлен на {email}, действует 5 минут', needBindCode:'Сначала отправьте код из email и введите его выше', confirmBind:'Подтвердить привязку', confirmUnbind:'Подтвердить отвязку', bindSuccess:'Привязано', unbindSuccess:'Отвязано', alreadyBound:'Этот способ входа уже привязан', alreadyBoundOther:'Этот аккаунт уже привязан к другому аккаунту', notBoundError:'Этот способ входа ещё не привязан', codeLocked:'Слишком много неверных кодов, запросите новый код', tgBindHint:'Отправьте код {code} боту {bot} в Telegram, затем нажмите «Подтвердить привязку»', tgLoginHint:'Отправьте код {code} боту {bot} в Telegram, затем нажмите «Я отправил, войти»', tgNotConfigured:'Администратор не настроил Telegram-бота, привязка недоступна', telegramProofNotFound:'Бот ещё не получил ваш код. Сначала отправьте его в Telegram, затем подтвердите', telegramProofInvalid:'Код Telegram недействителен или истёк', telegramProofExpired:'Срок действия кода Telegram истёк, запросите новый', googleNotBound:'Этот Google-аккаунт был отвязан. Привяжите его снова, чтобы войти', telegramNotBound:'Этот Telegram-аккаунт не привязан ни к одному аккаунту', bindHistory:'История привязок', telegramLogin:'Войти через Telegram', tgSentLogin:'Я отправил, войти', getTgCode:'Получить код Telegram', loginId:'Имя пользователя или email', username:'Имя пользователя', usernameReadonly:'Имя пользователя изменить нельзя', changeEmail:'Сменить email', newEmail:'Новый email', sendCode:'Отправить код', codeTooFrequent:'Код отправляется слишком часто, попробуйте позже', changeCodeSent:'Код подтверждения отправлен на {email}, действует 5 минут', needChangeCode:'Сначала отправьте код и введите его', adminNoCode:'Администратор может изменить это без кода подтверждения', usernameTaken:'Это имя пользователя уже занято', usernameRequired:'Имя пользователя обязательно', invalidUsername:'Имя пользователя не должно содержать пробелы или @ и должно быть не длиннее 64 символов', emailChanged:'Email изменён', scrapeTestHint:'Только распознавание, ничего не сохраняется. Сохраните настройки после проверки.', reviewSnippet:'Фрагмент', success:'Готово', forgotPassword:'Забыли пароль', forgotHint:'Введите имя пользователя или email — мы отправим код на зарегистрированный email', resetCodeSent:'Код восстановления отправлен на {email}, действует 5 минут', resetPassword:'Сбросить пароль', passwordReset:'Пароль сброшен. Войдите с новым паролем', accountNotFound:'Аккаунт не найден', backToLogin:'Вернуться к входу' },
  fa: { home:'خانه', products:'محصولات', providers:'ارائه‌دهندگان', ranking:'رتبه‌بندی', admin:'مدیریت', account:'حساب', login:'ورود', register:'ثبت‌نام', logout:'خروج',
    heroTitle:'معاملات ارزان VPS و پایش لحظه‌ای موجودی', heroSub:'موجودی VPS ارائه‌دهندگان را در لحظه پایش کنید و شارژ مجدد را از دست ندهید.',
    inStock:'محصولات موجود', totalProviders:'تعداد ارائه‌دهندگان', totalProducts:'تعداد محصولات',
    featured:'منتخب', recent:'جدیدترین محصولات', viewAll:'مشاهده همه',
    filters:'فیلترها', location:'موقعیت', price:'قیمت (ماهانه)', cpu:'CPU', ram:'حافظه', storage:'فضا', traffic:'ترافیک', tags:'برچسب‌ها',
    virt:'مجازی‌سازی', cpuModel:'مدل CPU', disk:'نوع دیسک', port:'سرعت پورت', inStockOnly:'فقط موجودها', clearAll:'پاک کردن همه', results:'نتیجه',
    sortBy:'مرتب‌سازی', priceAsc:'قیمت: کم به زیاد', priceDesc:'قیمت: زیاد به کم', hot:'محبوبیت', newest:'جدیدترین', region:'بر اساس منطقه',
    cardView:'کارتی', listView:'فهرستی', searchPh:'جستجوی محصول، ارائه‌دهنده، مکان…', noResults:'محصولی مطابق فیلترها یافت نشد', noResultsHint:'کلیدواژه دیگری را امتحان کنید یا فیلترها را پاک کنید.',
    buy:'خرید', outOfStock:'ناموجود', delisted:'از فروش خارج شده', archiveSnapshot:'آرشیو {d}', buyOutOfStock:'ناموجود', unknownStock:'موجودی نامشخص', needLoginStock:'نیاز به ورود', needVerifyStock:'نیاز به تأیید', subscribe:'اشتراک', subscribed:'مشترک شدید',
    details:'جزئیات', compare:'مقایسه', compareAdd:'افزودن به مقایسه', compareRemove:'حذف', clearCompare:'پاک کردن', compareTitle:'مقایسه محصولات', compareEmpty:'هنوز چیزی انتخاب نشده است. ۲ تا ۴ محصول را برای مقایسه انتخاب کنید.',
    perMonth:'/ماه', perYear:'/سال', original:'قیمت اصلی', locations:'مکان‌ها', testIp:'IP تست', views:'بازدید', clicks:'کلیک', sourcePage:'صفحه منبع',
    email:'ایمیل', password:'گذرواژه', name:'نام', telegram:'نام کاربری تلگرام', loginTitle:'ورود', registerTitle:'ایجاد حساب',
    googleLogin:'ادامه با Google', turnstileNotConfigured:'مدیر هنوز احراز هویت انسانی را پیکربندی نکرده است، ثبت‌نام فعلاً در دسترس نیست', turnstileFailed:'احراز هویت انسانی ناموفق بود',
    invalidCredentials:'نام کاربری/ایمیل یا گذرواژه نادرست است', passwordTooShort:'گذرواژه باید حداقل ۸ کاراکتر باشد', emailTaken:'این ایمیل قبلاً ثبت شده است', invalidEmail:'قالب ایمیل نادرست است', verifyEmailTitle:'تأیید ایمیل', verificationCode:'کد تأیید', verifyCode:'تأیید', resendCode:'ارسال دوباره کد', codeSent:'کد تأیید به {email} ارسال شد؛ ۱۵ دقیقه معتبر است', codeExpired:'کد منقضی شده است، لطفاً دوباره ارسال کنید', invalidCode:'کد تأیید نادرست است', emailNotConfigured:'ارسال ایمیل پیکربندی نشده است، با مدیر تماس بگیرید', emailSendFailed:'ارسال کد ناموفق بود، لطفاً بعداً تلاش کنید', alreadyVerified:'این ایمیل قبلاً تأیید شده است', emailNotVerified:'ایمیل هنوز تأیید نشده است، ابتدا آن را تأیید کنید',
    needsContact:'لطفاً ابتدا نام کاربری تلگرام یا ایمیل خود را در صفحه حساب وارد کنید', accountSaved:'ذخیره شد', mySubscriptions:'اشتراک‌های من', subscriptionManage:'مدیریت اشتراک‌ها', notifications:'سوابق اعلان',
    noSubscriptions:'هنوز اشتراکی ندارید', contactHint:'هشدارهای شارژ مجدد به اطلاعات تماس اینجا ارسال می‌شود.',
    scrape:'دریافت ارائه‌دهنده', scrapeUrl:'آدرس وب‌سایت ارائه‌دهنده', scrapeStart:'شروع دریافت', scrapePreview:'پیش‌نمایش دریافت', applyScrape:'ذخیره در کاتالوگ', productsFound:'محصول',
    noProductsFound:'محصولی شناسایی نشد. آدرس را بررسی کنید یا دستی اضافه کنید.', settings:'تنظیمات', stockInterval:'بازه بررسی موجودی (دقیقه، حداقل ۱)', tgToken:'توکن ربات تلگرام',
    smtp:'تنظیمات SMTP', google:'ورود با یک کلیک Google', turnstile:'Cloudflare Turnstile', changePassword:'تغيير كلمة المرور', currentPassword:'كلمة المرور الحالية', newPassword:'كلمة المرور الجديدة', confirmPassword:'تأكيد كلمة المرور الجديدة', passwordChanged:'تم تغيير كلمة المرور', passwordMismatch:'كلمتا المرور الجديدتان غير متطابقتين', wrongCurrentPassword:'كلمة المرور الحالية غير صحيحة', siteSettings:'إعدادات الموقع', siteName:'نام سایت', siteLogo:'لوگوی سایت', siteLogoHint:'نشانی تصویر لوگو — خالی بگذارید تا لوگو نمایش داده نشود (پیش‌فرض /logo.png)', bannerSettings:'إعدادات اللافتة', navSettings:'إعدادات التنقل', tagSettings:'إعدادات الوسوم', backupRestore:'النسخ الاحتياطي والاستعادة', systemInfo:'معلومات النظام', downloadBackup:'تنزيل نسخة احتياطية', restoreBackup:'استعادة نسخة احتياطية', restoreConfirm:'ستؤدي الاستعادة إلى استبدال قاعدة البيانات الحالية وإعادة تشغيل الخادم. هل تريد المتابعة؟', restoreDone:'تمت استعادة النسخة الاحتياطية، وجارٍ إعادة تشغيل الخادم', enableBanner:'تفعيل اللافتة', autoplay:'تشغيل تلقائي', carouselInterval:'فترة التبديل (ثوانٍ)', slide:'شريحة', bannerImage:'نشانی تصویر', bannerTitle:'عنوان', bannerLink:'پیوند', bannerEmptyHint:'اگر فهرست خالی باشد، ۵ بنر داخلی نمایش داده می‌شود. برای پنهان کردن چرخانه، «فعال‌سازی بنر» را خاموش کنید.', tagLibrary:'کتابخانه برچسب‌ها', tagAdd:'افزودن برچسب', tagOrphans:'برچسب‌های خارج از کتابخانه', tagOrphansHint:'این برچسب‌ها در محصولات استفاده می‌شوند اما در کتابخانه نیستند. با افزودن آن‌ها می‌توانید هنگام ویرایش محصول انتخابشان کنید.', tagAdopt:'افزودن به کتابخانه', tagDeleteConfirm:'این برچسب به‌طور خودکار از محصولات و موضوعاتی که از آن استفاده می‌کنند حذف می‌شود. حذف شود؟', tagUsage:'{p} محصول و {t} موضوع از آن استفاده می‌کنند', tagSyncDone:'همگام‌سازی شد: {p} محصول، {t} موضوع', tagLibraryEmpty:'کتابخانه برچسب‌ها خالی است. ابتدا در «کتابخانه برچسب‌ها» در منوی مدیریت برچسب اضافه کنید.', tagType:'نوع', tagTypeNav:'دنبال‌کننده ناوبری', tagTypeCustom:'سفارشی', tagFollowNav:'دنبال کردن برچسب ناوبری', tagSelectNav:'انتخاب برچسب ناوبری', tagNavBound:'متصل به ناوبری', tagFollowsNavNote:'این برچسب از برچسب ناوبری پیروی می‌کند؛ تغییر نام را در تنظیمات ناوبری انجام دهید', tagNavAlreadyBound:'این برچسب ناوبری قبلاً یک برچسب دنبال‌کننده دارد', tagGroupNav:'دنبال‌کننده ناوبری', tagGroupCustom:'سفارشی', continent:'قاره', country:'کشور', region:'منطقه', tagUnclassified:'بدون دسته‌بندی', deleteSelected:'حذف موارد انتخاب‌شده', tagChipHint:'برای انتخاب کلیک کنید، برای لغو دوباره کلیک کنید؛ برای تغییر نام دوبار کلیک کنید', tagBatchDeleteConfirm:'آیا {n} برچسب انتخاب‌شده حذف شود؟ آن‌ها به‌طور خودکار از محصولات و موضوعاتی که از آن‌ها استفاده می‌کنند حذف می‌شوند.', tagBatchDeleteFailed:'حذف {n} برچسب ناموفق بود: {names}', tagTypeLocation:'موقعیت', tagNavHiddenNote:'برچسب‌هایی که از ناوبری پیروی می‌کنند اینجا نمایش داده نمی‌شوند؛ آن‌ها را در تنظیمات ناوبری مدیریت کنید.', tagOrphanLocations:'موقعیت‌های خارج از کتابخانه', tagOrphanLocationsHint:'این نام‌های موقعیت در محصولات استفاده می‌شوند اما هنوز در کتابخانه موقعیت نیستند. با افزودن آن‌ها می‌توانید هنگام ویرایش محصول انتخابشان کنید.', locationInputPh:'موقعیت را تایپ کنید، Enter برای افزودن…', locationInputHint:'هنگام تایپ به‌طور خودکار با کتابخانه موقعیت تطبیق داده می‌شود؛ ورودی بدون تطابق هم می‌تواند همان‌طور که هست اضافه شود.', cardDisplay:'نمایش کارت', cardDragHint:'برای تغییر ترتیب ردیف‌های مشخصات کارت بکشید (قیمت و موجودی در جای خود می‌مانند)', seconds:'ثوانٍ', accountSecurity:'أمان الحساب', notifySettings:'إعدادات الإشعارات', loginSettings:'إعدادات تسجيل الدخول', users:'المستخدمون', subscriptions:'الاشتراكات', dbSize:'حجم قاعدة البيانات', uptime:'مدة التشغيل', selectBackupFile:'اختر ملف النسخة الاحتياطية', restore:'استعادة', save:'ذخیره', saved:'ذخیره شد', edit:'ویرایش', delete:'حذف', add:'افزودن',
    confirmDelete:'آیا مطمئن هستید که می‌خواهید حذف کنید؟', stockCheckNow:'بررسی موجودی اکنون', scrapeJobs:'سوابق دریافت', website:'وب‌سایت', logo:'لوگو', description:'توضیحات', company:'شرکت',
    founded:'سال تأسیس', rating:'امتیاز', premium:'ویژه', verified:'تأییدشده', stock:'موجودی', actions:'اقدامات', back:'بازگشت', loading:'در حال بارگذاری…',
    prev:'قبلی', next:'بعدی', page:'صفحه', of:'از', loginRequired:'لطفاً ابتدا وارد شوید', adminRequired:'دسترسی مدیر لازم است', goLogin:'رفتن به ورود',
    productDetail:'جزئیات محصول', providerProducts:'محصولات این ارائه‌دهنده', inStockCount:'موجود', foundedYear:'تأسیس', companyLbl:'شرکت', ratingLbl:'امتیاز',
    ramLbl:'حافظه', storageLbl:'فضا', trafficLbl:'ترافیک', unlimited:'نامحدود', ipv4Lbl:'IPv4', ipv6Lbl:'IPv6', ipLbl:'IP', archLbl:'معماری', portLbl:'پورت', diskLbl:'نوع دیسک',
    virtLbl:'مجازی‌سازی', containerTypeLbl:'نوع کانتینر', cpuModelLbl:'مدل CPU', cpuLbl:'CPU', priceLbl:'قیمت', updatedAt:'آخرین بررسی موجودی', buyNow:'خرید اکنون',
    home_desc:'معاملات ارزان VPS و پایش لحظه‌ای موجودی', footer:'داده‌ها از وب‌سایت ارائه‌دهندگان و فهرست‌های عمومی است؛ قیمت نهایی در صفحه ارائه‌دهنده معتبر است.',
    registerFirst:'حساب ندارید؟', loginFirst:'حساب دارید؟', logoutOk:'خارج شدید', welcome:'سلام', myAccount:'حساب من', saveAccount:'ذخیره حساب',
    adminProviders:'ارائه‌دهندگان', adminProducts:'محصولات', adminSettings:'تنظیمات', adminScrape:'دریافت ارائه‌دهنده', adminJobs:'سوابق دریافت', siteStats:'آمار سایت', userManagement:'مدیریت کاربران', totalVisits:'کل بازدیدها', uniqueVisitors:'بازدیدکنندگان یکتا', todayVisits:'بازدیدهای امروز', retentionNote:'سوابق بازدید ۳۰ روز نگهداری می‌شوند و پس از انقضا به‌طور خودکار پاک می‌شوند', byCountry:'بر اساس کشور', byDay:'بر اساس روز', recentVisits:'بازدیدهای اخیر', clearStats:'پاک کردن آمار', clearStatsConfirm:'همه آمار بازدید پاک شود؟', cleanExpired:'پاک کردن داده‌های منقضی', cleanExpiredConfirm:'سوابق بازدید قدیمی‌تر از ۳۰ روز، نشست‌های منقضی و سوابق قدیمی دریافت پاک شوند؟', cleaned:'پاک شد', noVisits:'هنوز سابقه بازدیدی نیست', noUsers:'هنوز کاربری نیست', view:'مشاهده', backToList:'بازگشت به فهرست', deleteUser:'حذف کاربر', deleteUserConfirm:'این کاربر حذف شود؟ اشتراک‌های او نیز حذف خواهند شد.', userDeleted:'کاربر حذف شد', noNotifications:'اعلانی نیست', registeredAt:'زمان ثبت‌نام', subCount:'اشتراک‌ها', isAdmin:'مدیر', yes:'بله', no:'خیر', channel:'کانال', message:'پیام',
    smtpHost:'سرور SMTP', smtpPort:'پورت', smtpSecure:'SSL', smtpUser:'نام کاربری', smtpPass:'گذرواژه', smtpFrom:'فرستنده',
    googleClientId:'Google Client ID', googleClientSecret:'Google Client Secret', turnstileSiteKey:'Turnstile Site Key', turnstileSecretKey:'Turnstile Secret Key',
    applied:'ذخیره شد', skippedDup:'مورد تکراری رد شد', newProvider:'ارائه‌دهنده جدید', addProvider:'افزودن ارائه‌دهنده', addProduct:'افزودن محصول',
    total:'مجموع', hotScore:'امتیاز محبوبیت', pendingConfig:'پیکربندی نشده', pendingLink:'ابتدا به ربات پیام دهید', sent:'ارسال شد', failed:'ارسال ناموفق',
    selectLang:'زبان', followSystem:'پیروی از سیستم', followSystemLang:'پیروی از زبان سیستم', theme:'تم', themeLight:'روشن', themeDark:'تیره', currency:'واحد پول', searchSuggest:'پیشنهادها', all:'همه', min:'حداقل', max:'حداکثر',
    status:'وضعیت', createdAt:'ایجاد شده', url:'آدرس', result:'نتیجه', noJobs:'هنوز سابقه‌ای نیست', editProduct:'ویرایش محصول', editProvider:'ویرایش ارائه‌دهنده',
    buyUrl:'پیوند خرید', sourceUrl:'پیوند منبع', featuredLbl:'منتخب', hotLbl:'امتیاز محبوبیت', slug:'شناسه', required:'الزامی', optional:'اختیاری',
    scrapeNote:'دریافت به روش اکتشافی است — چیدمان ارائه‌دهندگان متفاوت است، پس پیش از ذخیره بررسی کنید.',
    scrapeRules:'کتابخانه قوانین', ruleName:'نام قانون', ruleKind:'نوع قانون', rulePriority:'اولویت', ruleEnabled:'فعال', ruleUrlPatterns:'ویژگی‌های URL (هر خط یکی، در صورت تطابق اعمال می‌شود)', rulePagePatterns:'ویژگی‌های صفحه (هر خط یکی، در صورت وجود در صفحه اعمال می‌شود)', ruleSelectors:'انتخابگرها (هر خط یکی)', ruleOnlyWhenFew:'فقط وقتی محصولات کمی یافت شده اجرا شود', ruleHeadingTags:'برچسب‌های عنوان', ruleAdd:'افزودن قانون', ruleEdit:'ویرایش قانون', ruleFound:'یافت‌شده', ruleSkipped:'رد شده', ruleApplied:'اعمال‌شده', ruleMoveUp:'بالا', ruleMoveDown:'پایین', ruleDeleteConfirm:'این قانون حذف شود؟', ruleShared:'قانون مشترک', ruleProviderOnly:'قانون ارائه‌دهنده', ruleSaved:'قانون ذخیره شد', ruleDeleted:'قانون حذف شد',
    kindSelector:'انتخابگر', kindHeading:'بخش‌بندی بر اساس عنوان', kindLabelPrices:'قیمت‌های برچسبی', kindIconSpecs:'مشخصات آیکنی', kindArchive:'جایگزین بایگانی', kindArchiveHistory:'تاریخچه بایگانی', kindTwinDedup:'حذف موارد تکراری', kindFourSpecs:'چهار مشخصه',
    scrapeConfig:'تنظیمات دریافت', scrapeConfigEntry:'URL ورودی', scrapeConfigExclude:'مسیرهای مستثنا (هر خط یکی)', scrapeConfigInclude:'فقط این مسیرها (هر خط یکی، خالی = همه)', scrapeConfigSitemap:'یافتن پیوندها از طریق sitemap', scrapeConfigFollowLinks:'دنبال کردن پیوندهای داخل سایت', scrapeConfigMaxPages:'حداکثر صفحه', scrapeConfigMaxProducts:'حداکثر محصول', scrapePrefer:'قوانین اولویت‌دار', scrapeDisable:'قوانین غیرفعال', scrapeProviderRule:'قانون ارائه‌دهنده', scrapeConfigNoSaved:'هنوز تنظیماتی ذخیره نشده — از مقادیر پیش‌فرض استفاده می‌شود', scrapeConfigSaved:'تنظیمات ذخیره شد', scrapeConfigReset:'بازنشانی به پیش‌فرض', scrapeTest:'دریافت آزمایشی', scrapeTestRun:'اجرای دریافت آزمایشی',
    ruleResults:'نتایج هر قانون', pageChecks:'بررسی چهار مشخصه صفحه', pageCheckIsProduct:'محصول است؟', pageCheckProducts:'تعداد یافت‌شده', reviewList:'نیازمند بازبینی (یک مورد کم است)', reviewMissing:'کمبود',
    liveCount:'در فروش', historyCount:'تاریخچه', archiveStatus:'بایگانی', scrapeConfigBtn:'تنظیمات دریافت', recheckNote:'مقادیر کمتر از ۱ دقیقه به ۱ دقیقه گرد می‌شوند.',
    tgHint:'برای دریافت اعلان، مشترک باید ابتدا یک بار به ربات پیام دهد.', smtpHint:'برای غیرفعال کردن اعلان ایمیلی خالی بگذارید.',
    noProviders:'هنوز ارائه‌دهنده‌ای نیست', noRanking:'هنوز داده رتبه‌بندی نیست', backHome:'بازگشت به خانه', notFound:'صفحه یافت نشد',
    navBudget:'مقرون‌به‌صرفه', navPremium:'لوکس', navPerformance:'عملکرد', navDedicated:'اختصاصی', navUnlock:'آنلاک', navRoutes:'مسیرها',
    navBudgetDesc:'طرح‌های ارزان زیر ۲ دلار در ماه.', navPremiumDesc:'مسیرهای ویژه و طرح‌های لوکس.', navPerformanceDesc:'طرح‌های پرقدرت با CPU قوی و دیسک سریع.',
    navDedicatedDesc:'محصولات سرور اختصاصی.', navUnlockDesc:'طرح‌هایی که قفل سرویس‌های پخش را باز می‌کنند.', navRoutesDesc:'مسیرهای ویژه (CN2، 9929، BGP و غیره).',
    budgetPlans:'طرح‌های مقرون‌به‌صرفه', premiumPlans:'طرح‌های لوکس', hotProducts:'محصولات داغ', myAlerts:'هشدارهای من',
    homeEmpty:'هنوز محصولی برای نمایش نیست. بخش‌های صفحه اصلی فقط محصولات ارائه‌دهندگان واقعی افزوده‌شده توسط مدیر را نشان می‌دهند؛ محصولات ارائه‌دهندگان پیش‌فرض در فهرست کامل و دسته‌ها دیده می‌شوند.',
    domestic:'داخلی', overseas:'خارجی', regionUnset:'تنظیم نشده', regionLabel:'منطقه', defaultProvider:'ارائه‌دهنده پیش‌فرض',
    tgContact:'تماس تلگرام', contactUs:'تماس با ما', cooperation:'همکاری', copyrightNotice:'اعلامیه حق نشر',
    footerContact:'تماس در پاصفحه', footerEmail:'ایمیل تماس', footerTelegram:'تلگرام تماس', contactNotPublic:'صاحب سایت هنوز اطلاعات تماس را منتشر نکرده است',
    navTagsAdmin:'مدیریت برچسب‌های ناوبری', navTagName:'نام برچسب', navTagMatch:'قوانین تطابق', matchKeywords:'کلیدواژه‌ها', matchTags:'برچسب‌ها',
    moveUp:'بالا', moveDown:'پایین', navTagTitle:'عنوان صفحه', navTagDesc:'توضیح صفحه', addNavTag:'افزودن برچسب',
    matchMode:'تطابق بر اساس', matchByKeyword:'کلیدواژه', matchByTag:'برچسب', matchPrice:'بازه قیمت', minPrice:'حداقل قیمت', maxPrice:'حداکثر قیمت',
    quickLinks:'پیوندهای سریع', about:'درباره', footerDesc:'NodeAtlas معاملات VPS و موجودی لحظه‌ای ارائه‌دهندگان سراسر جهان را گرد می‌آورد تا سریع سرور مناسب و ارزان را پیدا کنید.',
    contactBody:'ارائه‌دهندگانی که می‌خواهند محصول ثبت کنند یا اطلاعات را اصلاح کنند، می‌توانند با صاحب سایت تماس بگیرند؛ بازدیدکنندگان نیز می‌توانند مشکلات را از طریق زیر گزارش دهند.',
    coopBody:'ما از همکاری با ارائه‌دهندگان VPS استقبال می‌کنیم: ثبت محصول، معرفی تخفیف‌ها و اتصال پایش موجودی. برای همکاری نام ارائه‌دهنده، وب‌سایت و نوع همکاری را به صاحب سایت اطلاع دهید.',
    copyrightBody:'نام‌ها، لوگوها و اطلاعات محصولات متعلق به صاحبان آن‌هاست. محتوای این سایت صرفاً برای مرجع است؛ قیمت و موجودی نهایی در وب‌سایت ارائه‌دهنده معتبر است. برای گزارش تخلف با صاحب سایت تماس بگیرید.' , bindMethods:'اتصال روش‌های ورود', bindGoogle:'اتصال Google', bindTelegram:'اتصال تلگرام', bindAction:'اتصال', unbind:'لغو اتصال', bound:'متصل شده', notBound:'متصل نشده', sendBindCode:'ارسال کد', bindCodeSent:'کد اتصال به {email} ارسال شد؛ ۵ دقیقه معتبر است', needBindCode:'ابتدا کد ایمیل را ارسال و وارد کنید', confirmBind:'تأیید اتصال', confirmUnbind:'تأیید لغو اتصال', bindSuccess:'متصل شد', unbindSuccess:'اتصال لغو شد', alreadyBound:'این روش ورود قبلاً متصل شده است', alreadyBoundOther:'این حساب قبلاً به حساب دیگری متصل شده است', notBoundError:'این روش ورود هنوز متصل نشده است', codeLocked:'دفعات خطا زیاد است، لطفاً کد جدیدی درخواست کنید', tgBindHint:'کد {code} را در تلگرام به ربات {bot} ارسال کنید، سپس «تأیید اتصال» را بزنید', tgLoginHint:'کد {code} را در تلگرام به ربات {bot} ارسال کنید، سپس «ارسال کردم، ورود» را بزنید', tgNotConfigured:'مدیر هنوز ربات تلگرام را پیکربندی نکرده است', telegramProofNotFound:'ربات هنوز کد شما را دریافت نکرده است. ابتدا آن را در تلگرام ارسال کنید', telegramProofInvalid:'کد تلگرام نامعتبر است یا منقضی شده است', telegramProofExpired:'کد تلگرام منقضی شده است، لطفاً دوباره درخواست کنید', googleNotBound:'این حساب Google لغو اتصال شده است. دوباره متصل کنید', telegramNotBound:'این حساب تلگرام به هیچ حسابی متصل نیست', bindHistory:'سابقه اتصال', telegramLogin:'ورود با تلگرام', tgSentLogin:'ارسال کردم، ورود', getTgCode:'دریافت کد تلگرام', loginId:'نام کاربری یا ایمیل', username:'نام کاربری', usernameReadonly:'نام کاربری قابل تغییر نیست', changeEmail:'تغییر ایمیل', newEmail:'ایمیل جدید', sendCode:'ارسال کد', codeTooFrequent:'کد خیلی زود ارسال شد، لطفاً بعداً تلاش کنید', changeCodeSent:'کد تأیید به {email} ارسال شد؛ ۵ دقیقه معتبر است', needChangeCode:'ابتدا کد را ارسال و وارد کنید', adminNoCode:'مدیر می‌تواند بدون کد تأیید تغییر دهد', usernameTaken:'این نام کاربری قبلاً گرفته شده است', usernameRequired:'نام کاربری الزامی است', invalidUsername:'نام کاربری نباید شامل فاصله یا @ باشد و حداکثر ۶۴ کاراکتر باشد', emailChanged:'ایمیل تغییر کرد', scrapeTestHint:'فقط شناسایی اجرا می‌شود و چیزی ذخیره نمی‌شود. پس از تأیید، تنظیمات را ذخیره کنید.', reviewSnippet:'گزیده', success:'موفق', forgotPassword:'فراموشی گذرواژه', forgotHint:'نام کاربری یا ایمیل را وارد کنید؛ کد را به ایمیل ثبت‌شده می‌فرستیم', resetCodeSent:'کد بازیابی به {email} ارسال شد؛ ۵ دقیقه معتبر است', resetPassword:'بازنشانی گذرواژه', passwordReset:'گذرواژه بازنشانی شد؛ با گذرواژه جدید وارد شوید', accountNotFound:'حساب یافت نشد', backToLogin:'بازگشت به ورود' },
};

function resolveLang() {
  const saved = localStorage.getItem('sim_lang') || 'system';
  if (saved !== 'system' && I18N[saved]) return saved;
  const nav = (navigator.language || 'en').slice(0, 2).toLowerCase();
  const map = { zh: 'zh', ja: 'ja', ko: 'ko', ru: 'ru', fa: 'fa' };
  return map[nav] || 'en';
}
let LANG = resolveLang();
function t(key) { return (I18N[LANG] && I18N[LANG][key]) || I18N.en[key] || key; }

// ---------------- state ----------------
const state = {
  user: null, config: null, filtersMeta: null,
  currency: localStorage.getItem('sim_currency') || 'USD',
  view: localStorage.getItem('sim_view') || 'card',
  compare: new Set(JSON.parse(localStorage.getItem('sim_compare') || '[]')),
  home: null, list: null, listQuery: null, navTags: null, adminUnreadMessages: 0,
};

const ICONS = {
  cpu: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="6" y="6" width="12" height="12" rx="2"/><path d="M9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4"/></svg>',
  ram: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="7" width="20" height="10" rx="2"/><path d="M6 11v2M10 11v2M14 11v2M18 11v2"/></svg>',
  storage: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6"/><path d="M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/></svg>',
  traffic: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 16V4M7 4L3 8M7 4l4 4M17 8v12M17 20l4-4M17 20l-4-4"/></svg>',
  ip: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.9 5.7 3.9 9s-1.4 6.4-3.9 9c-2.5-2.6-3.9-5.7-3.9-9S9.5 5.6 12 3z"/></svg>',
  virt: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2l9 5-9 5-9-5 9-5z"/><path d="M3 12l9 5 9-5M3 17l9 5 9-5"/></svg>',
  tag: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20.6 13.4L11 3H4v7l9.6 10.4a2 2 0 0 0 2.8 0l4.2-4.2a2 2 0 0 0 0-2.8z"/><circle cx="7.5" cy="7.5" r="1" fill="currentColor"/></svg>',
  gauge: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 15l4-6"/><path d="M4 14a8 8 0 1 1 16 0"/><path d="M2 19h20"/></svg>',
  tg: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M21.9 4.6L18.8 19a1.5 1.5 0 0 1-2.3 1L12 16.7l-2.2 2.1a1 1 0 0 1-.7.3h-.1a1 1 0 0 1-.8-1.3l.7-2.6L3.6 12a1.1 1.1 0 0 1 .9-1.9l16.3-6.3c.9-.4 1.7.4 1.1 1.8zM8.6 13.3l8.5-5.4c.2-.1.3.2.1.3l-6.9 6.3-.3 2.9-1.4-4.1z"/></svg>',
  message: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>',
  mail: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/></svg>',
  globe: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.9 5.7 3.9 9s-1.4 6.4-3.9 9c-2.5-2.6-3.9-5.7-3.9-9S9.5 5.6 12 3z"/></svg>',
  sun: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>',
  moon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/></svg>',
  themeSystem: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor" stroke="none"/></svg>',
};
function tgUrl(v) {
  if (!v) return null;
  const s = String(v).trim();
  if (!s) return null;
  if (/^https?:\/\//i.test(s)) return s;
  return 'https://t.me/' + s.replace(/^@/, '');
}
function tgButtonHtml(p, small) {
  const url = tgUrl(p.provider_telegram);
  if (!url) return '';
  return `<a class="btn tg${small ? ' small' : ''}" href="${esc(url)}" target="_blank" rel="noopener" title="Telegram" aria-label="Telegram"><span class="spec-ic">${ICONS.tg}</span>Telegram</a>`;
}
function regionBadge(region) {
  if (region === 'domestic') return `<span class="badge region">${esc(t('domestic'))}</span>`;
  if (region === 'overseas') return `<span class="badge region">${esc(t('overseas'))}</span>`;
  return '';
}
async function loadNavTags() {
  if (state.navTags) return state.navTags;
  try {
    const d = await api('/api/nav-tags');
    state.navTags = d.items || [];
  } catch { state.navTags = []; }
  return state.navTags;
}
function tagLabel(tag) {
  if (tag.labelKey) return t(tag.labelKey);
  return tag.label || tag.id;
}
function tagHref(tag) {
  switch (tag.kind) {
    case 'home': return '/';
    case 'topic': return '/topic/' + encodeURIComponent(tag.id);
    case 'providers': return '/providers';
    case 'subscriptions': return '/account';
    case 'admin': return '/admin';
    default: return '/';
  }
}
const FX_SYMBOLS = { USD: '$', CNY: '¥', EUR: '€' };
function fxRate(cur) {
  if (!state.config || !state.config.fx) return 1;
  const rates = state.config.fx;
  return rates[cur] != null ? Number(rates[cur]) : 1;
}
function fmtPrice(usd, per) {
  if (usd == null) return '—';
  const cur = state.currency;
  const v = usd * fxRate(cur);
  const sym = FX_SYMBOLS[cur] || cur + ' ';
  const s = v >= 100 ? v.toFixed(0) : v.toFixed(2);
  return `${sym}${s}${per || ''}`;
}
function fmtRam(mb) {
  if (mb == null) return '—';
  return mb >= 1024 ? `${(mb / 1024).toFixed(mb % 1024 === 0 ? 0 : 1)}GB` : `${mb}MB`;
}
function fmtGB(gb) {
  if (gb == null) return '—';
  return gb >= 1024 ? `${(gb / 1024).toFixed(gb % 1024 === 0 ? 0 : 1)}TB` : `${gb}GB`;
}
function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
// Display price: only billing periods the merchant actually offers.
// A yearly-only plan shows the yearly price alone — never a derived
// monthly figure the merchant does not sell.
function priceParts(p) {
  const parts = [];
  if (p.price_year != null) parts.push({ cls: 'y', text: fmtPrice(p.price_year, t('perYear')) });
  if (p.price_month != null) parts.push({ cls: 'm', text: fmtPrice(p.price_month, t('perMonth')) });
  return parts;
}
function priceHtml(p) {
  const parts = priceParts(p);
  if (!parts.length) return '<span class="m">—</span>';
  return parts.map(x => `<span class="${x.cls}">${x.text}</span>`).join(' ');
}
function priceText(p) {
  const parts = priceParts(p);
  return parts.length ? parts.map(x => x.text).join(' / ') : '—';
}

// City -> [flag, country (zh), country (en), city name (zh)].
// Display only: the backend still stores English city names (see
// scraper.go knownCities). Every city in knownCities is listed here;
// a city missing from the map is shown as-is, so a future scrape
// with a new city never breaks the display.
const LOC_CITY = {
  // Each entry: [flag, country zh, country en, city zh, state zh, state en].
  // State is '' where there is no clear admin division; the display then
  // falls back to country + city. Keep in sync with locCityInfo in
  // handlers.go (backend search expansion).
  // United States
  'Los Angeles': ['🇺🇸', '美国', 'United States', '洛杉矶', '加利福尼亚', 'California'],
  'New York': ['🇺🇸', '美国', 'United States', '纽约', '纽约州', 'New York'],
  'San Jose': ['🇺🇸', '美国', 'United States', '圣何塞', '加利福尼亚', 'California'],
  'Seattle': ['🇺🇸', '美国', 'United States', '西雅图', '华盛顿州', 'Washington'],
  'Chicago': ['🇺🇸', '美国', 'United States', '芝加哥', '伊利诺伊州', 'Illinois'],
  'Dallas': ['🇺🇸', '美国', 'United States', '达拉斯', '得克萨斯州', 'Texas'],
  'Miami': ['🇺🇸', '美国', 'United States', '迈阿密', '佛罗里达州', 'Florida'],
  'Portland': ['🇺🇸', '美国', 'United States', '波特兰', '俄勒冈州', 'Oregon'],
  'Salt Lake': ['🇺🇸', '美国', 'United States', '盐湖城', '犹他州', 'Utah'],
  'Tampa': ['🇺🇸', '美国', 'United States', '坦帕', '佛罗里达州', 'Florida'],
  'Detroit': ['🇺🇸', '美国', 'United States', '底特律', '密歇根州', 'Michigan'],
  'Ashburn': ['🇺🇸', '美国', 'United States', '阿什本', '弗吉尼亚州', 'Virginia'],
  'Atlanta': ['🇺🇸', '美国', 'United States', '亚特兰大', '佐治亚州', 'Georgia'],
  'Buffalo': ['🇺🇸', '美国', 'United States', '布法罗', '纽约州', 'New York'],
  'Phoenix': ['🇺🇸', '美国', 'United States', '凤凰城', '亚利桑那州', 'Arizona'],
  // Hong Kong
  'Hong Kong': ['🇭🇰', '香港', 'Hong Kong', '香港', '', ''],
  // Japan
  'Tokyo': ['🇯🇵', '日本', 'Japan', '东京', '东京都', 'Tokyo'],
  'Osaka': ['🇯🇵', '日本', 'Japan', '大阪', '大阪府', 'Osaka'],
  // Singapore
  'Singapore': ['🇸🇬', '新加坡', 'Singapore', '新加坡', '', ''],
  // Australia
  'Sydney': ['🇦🇺', '澳大利亚', 'Australia', '悉尼', '新南威尔士州', 'New South Wales'],
  'Melbourne': ['🇦🇺', '澳大利亚', 'Australia', '墨尔本', '维多利亚州', 'Victoria'],
  // South Korea
  'Seoul': ['🇰🇷', '韩国', 'South Korea', '首尔', '', ''],
  // Taiwan
  'Taipei': ['🇹🇼', '台湾', 'Taiwan', '台北', '', ''],
  // India
  'Mumbai': ['🇮🇳', '印度', 'India', '孟买', '', ''],
  // United Kingdom
  'London': ['🇬🇧', '英国', 'United Kingdom', '伦敦', '英格兰', 'England'],
  'Worcestershire': ['🇬🇧', '英国', 'United Kingdom', '伍斯特郡', '英格兰', 'England'],
  // Germany
  'Frankfurt': ['🇩🇪', '德国', 'Germany', '法兰克福', '', ''],
  'Dusseldorf': ['🇩🇪', '德国', 'Germany', '杜塞尔多夫', '', ''],
  'Falkenstein': ['🇩🇪', '德国', 'Germany', '法尔肯施泰因', '', ''],
  // Netherlands
  'Amsterdam': ['🇳🇱', '荷兰', 'Netherlands', '阿姆斯特丹', '', ''],
  // France
  'Paris': ['🇫🇷', '法国', 'France', '巴黎', '', ''],
  'Roubaix': ['🇫🇷', '法国', 'France', '鲁贝', '', ''],
  // Bulgaria
  'Sofia': ['🇧🇬', '保加利亚', 'Bulgaria', '索菲亚', '', ''],
  // Russia
  'Moscow': ['🇷🇺', '俄罗斯', 'Russia', '莫斯科', '', ''],
  // Canada
  'Toronto': ['🇨🇦', '加拿大', 'Canada', '多伦多', '安大略省', 'Ontario'],
  'Montreal': ['🇨🇦', '加拿大', 'Canada', '蒙特利尔', '魁北克省', 'Quebec'],
  'Vancouver': ['🇨🇦', '加拿大', 'Canada', '温哥华', '不列颠哥伦比亚省', 'British Columbia'],
  // New Zealand
  'Auckland': ['🇳🇿', '新西兰', 'New Zealand', '奥克兰', '', ''],
  // South Africa
  'Johannesburg': ['🇿🇦', '南非', 'South Africa', '约翰内斯堡', '', ''],
  // Turkey
  'Aydin': ['🇹🇷', '土耳其', 'Turkey', '艾登', '艾登省', 'Aydin'],
  'Istanbul': ['🇹🇷', '土耳其', 'Turkey', '伊斯坦布尔', '伊斯坦布尔省', 'Istanbul'],
  'Karachi': ['🇵🇰', '巴基斯坦', 'Pakistan', '卡拉奇', '信德省', 'Sindh'],
  'Dublin': ['🇮🇪', '爱尔兰', 'Ireland', '都柏林', '', ''],
  'Beauharnois': ['🇨🇦', '加拿大', 'Canada', '博阿努瓦', '魁北克省', 'Quebec'],
  // Finland
  'Helsinki': ['🇫🇮', '芬兰', 'Finland', '赫尔辛基', '', ''],
  // Sweden
  'Stockholm': ['🇸🇪', '瑞典', 'Sweden', '斯德哥尔摩', '', ''],
  // Switzerland
  'Zurich': ['🇨🇭', '瑞士', 'Switzerland', '苏黎世', '', ''],
  // Austria
  'Vienna': ['🇦🇹', '奥地利', 'Austria', '维也纳', '', ''],
  // Auto-recognition library: common datacenter cities worldwide, so a
  // new city from LET/scrape shows flag+country without manual edits.
  'Denver': ['🇺🇸', '美国', 'United States', '丹佛', '科罗拉多州', 'Colorado'],
  'Las Vegas': ['🇺🇸', '美国', 'United States', '拉斯维加斯', '内华达州', 'Nevada'],
  'Houston': ['🇺🇸', '美国', 'United States', '休斯敦', '得克萨斯州', 'Texas'],
  'San Francisco': ['🇺🇸', '美国', 'United States', '旧金山', '加利福尼亚', 'California'],
  'San Diego': ['🇺🇸', '美国', 'United States', '圣迭戈', '加利福尼亚', 'California'],
  'Sacramento': ['🇺🇸', '美国', 'United States', '萨克拉门托', '加利福尼亚', 'California'],
  'Fremont': ['🇺🇸', '美国', 'United States', '弗里蒙特', '加利福尼亚', 'California'],
  'Boston': ['🇺🇸', '美国', 'United States', '波士顿', '马萨诸塞州', 'Massachusetts'],
  'Washington': ['🇺🇸', '美国', 'United States', '华盛顿', '哥伦比亚特区', 'District of Columbia'],
  'Philadelphia': ['🇺🇸', '美国', 'United States', '费城', '宾夕法尼亚州', 'Pennsylvania'],
  'Pittsburgh': ['🇺🇸', '美国', 'United States', '匹兹堡', '宾夕法尼亚州', 'Pennsylvania'],
  'Charlotte': ['🇺🇸', '美国', 'United States', '夏洛特', '北卡罗来纳州', 'North Carolina'],
  'Raleigh': ['🇺🇸', '美国', 'United States', '罗利', '北卡罗来纳州', 'North Carolina'],
  'Nashville': ['🇺🇸', '美国', 'United States', '纳什维尔', '田纳西州', 'Tennessee'],
  'Memphis': ['🇺🇸', '美国', 'United States', '孟菲斯', '田纳西州', 'Tennessee'],
  'Kansas City': ['🇺🇸', '美国', 'United States', '堪萨斯城', '密苏里州', 'Missouri'],
  'St Louis': ['🇺🇸', '美国', 'United States', '圣路易斯', '密苏里州', 'Missouri'],
  'Minneapolis': ['🇺🇸', '美国', 'United States', '明尼阿波利斯', '明尼苏达州', 'Minnesota'],
  'Milwaukee': ['🇺🇸', '美国', 'United States', '密尔沃基', '威斯康星州', 'Wisconsin'],
  'Cleveland': ['🇺🇸', '美国', 'United States', '克利夫兰', '俄亥俄州', 'Ohio'],
  'Columbus': ['🇺🇸', '美国', 'United States', '哥伦布', '俄亥俄州', 'Ohio'],
  'Cincinnati': ['🇺🇸', '美国', 'United States', '辛辛那提', '俄亥俄州', 'Ohio'],
  'Indianapolis': ['🇺🇸', '美国', 'United States', '印第安纳波利斯', '印第安纳州', 'Indiana'],
  'Tucson': ['🇺🇸', '美国', 'United States', '图森', '亚利桑那州', 'Arizona'],
  'Albuquerque': ['🇺🇸', '美国', 'United States', '阿尔伯克基', '新墨西哥州', 'New Mexico'],
  'Salt Lake City': ['🇺🇸', '美国', 'United States', '盐湖城', '犹他州', 'Utah'],
  'Boise': ['🇺🇸', '美国', 'United States', '博伊西', '爱达荷州', 'Idaho'],
  'Reno': ['🇺🇸', '美国', 'United States', '里诺', '内华达州', 'Nevada'],
  'Honolulu': ['🇺🇸', '美国', 'United States', '檀香山', '夏威夷州', 'Hawaii'],
  'Anchorage': ['🇺🇸', '美国', 'United States', '安克雷奇', '阿拉斯加州', 'Alaska'],
  'Jacksonville': ['🇺🇸', '美国', 'United States', '杰克逊维尔', '佛罗里达州', 'Florida'],
  'Orlando': ['🇺🇸', '美国', 'United States', '奥兰多', '佛罗里达州', 'Florida'],
  'New Orleans': ['🇺🇸', '美国', 'United States', '新奥尔良', '路易斯安那州', 'Louisiana'],
  'Oklahoma City': ['🇺🇸', '美国', 'United States', '俄克拉荷马城', '俄克拉荷马州', 'Oklahoma'],
  'Austin': ['🇺🇸', '美国', 'United States', '奥斯汀', '得克萨斯州', 'Texas'],
  'San Antonio': ['🇺🇸', '美国', 'United States', '圣安东尼奥', '得克萨斯州', 'Texas'],
  'El Paso': ['🇺🇸', '美国', 'United States', '埃尔帕索', '得克萨斯州', 'Texas'],
  'Bend': ['🇺🇸', '美国', 'United States', '本德', '俄勒冈州', 'Oregon'],
  'Spokane': ['🇺🇸', '美国', 'United States', '斯波坎', '华盛顿州', 'Washington'],
  'Calgary': ['🇨🇦', '加拿大', 'Canada', '卡尔加里', '艾伯塔省', 'Alberta'],
  'Edmonton': ['🇨🇦', '加拿大', 'Canada', '埃德蒙顿', '艾伯塔省', 'Alberta'],
  'Ottawa': ['🇨🇦', '加拿大', 'Canada', '渥太华', '安大略省', 'Ontario'],
  'Winnipeg': ['🇨🇦', '加拿大', 'Canada', '温尼伯', '曼尼托巴省', 'Manitoba'],
  'Quebec City': ['🇨🇦', '加拿大', 'Canada', '魁北克市', '魁北克省', 'Quebec'],
  'Mexico City': ['🇲🇽', '墨西哥', 'Mexico', '墨西哥城', '', ''],
  'Sao Paulo': ['🇧🇷', '巴西', 'Brazil', '圣保罗', '', ''],
  'Santiago': ['🇨🇱', '智利', 'Chile', '圣地亚哥', '', ''],
  'Buenos Aires': ['🇦🇷', '阿根廷', 'Argentina', '布宜诺斯艾利斯', '', ''],
  'Bogota': ['🇨🇴', '哥伦比亚', 'Colombia', '波哥大', '', ''],
  'Lima': ['🇵🇪', '秘鲁', 'Peru', '利马', '', ''],
  'Manchester': ['🇬🇧', '英国', 'United Kingdom', '曼彻斯特', '英格兰', 'England'],
  'Birmingham': ['🇬🇧', '英国', 'United Kingdom', '伯明翰', '英格兰', 'England'],
  'Edinburgh': ['🇬🇧', '英国', 'United Kingdom', '爱丁堡', '苏格兰', 'Scotland'],
  'Glasgow': ['🇬🇧', '英国', 'United Kingdom', '格拉斯哥', '苏格兰', 'Scotland'],
  'Cardiff': ['🇬🇧', '英国', 'United Kingdom', '卡迪夫', '威尔士', 'Wales'],
  'Berlin': ['🇩🇪', '德国', 'Germany', '柏林', '', ''],
  'Munich': ['🇩🇪', '德国', 'Germany', '慕尼黑', '', ''],
  'Hamburg': ['🇩🇪', '德国', 'Germany', '汉堡', '', ''],
  'Nuremberg': ['🇩🇪', '德国', 'Germany', '纽伦堡', '', ''],
  'Stuttgart': ['🇩🇪', '德国', 'Germany', '斯图加特', '', ''],
  'Cologne': ['🇩🇪', '德国', 'Germany', '科隆', '', ''],
  'Dortmund': ['🇩🇪', '德国', 'Germany', '多特蒙德', '', ''],
  'Rotterdam': ['🇳🇱', '荷兰', 'Netherlands', '鹿特丹', '', ''],
  'Brussels': ['🇧🇪', '比利时', 'Belgium', '布鲁塞尔', '', ''],
  'Luxembourg': ['🇱🇺', '卢森堡', 'Luxembourg', '卢森堡', '', ''],
  'Marseille': ['🇫🇷', '法国', 'France', '马赛', '', ''],
  'Lyon': ['🇫🇷', '法国', 'France', '里昂', '', ''],
  'Strasbourg': ['🇫🇷', '法国', 'France', '斯特拉斯堡', '', ''],
  'Gravelines': ['🇫🇷', '法国', 'France', '格拉沃利讷', '', ''],
  'Madrid': ['🇪🇸', '西班牙', 'Spain', '马德里', '', ''],
  'Barcelona': ['🇪🇸', '西班牙', 'Spain', '巴塞罗那', '', ''],
  'Lisbon': ['🇵🇹', '葡萄牙', 'Portugal', '里斯本', '', ''],
  'Milan': ['🇮🇹', '意大利', 'Italy', '米兰', '', ''],
  'Rome': ['🇮🇹', '意大利', 'Italy', '罗马', '', ''],
  'Warsaw': ['🇵🇱', '波兰', 'Poland', '华沙', '', ''],
  'Krakow': ['🇵🇱', '波兰', 'Poland', '克拉科夫', '', ''],
  'Prague': ['🇨🇿', '捷克', 'Czechia', '布拉格', '', ''],
  'Budapest': ['🇭🇺', '匈牙利', 'Hungary', '布达佩斯', '', ''],
  'Bucharest': ['🇷🇴', '罗马尼亚', 'Romania', '布加勒斯特', '', ''],
  'Athens': ['🇬🇷', '希腊', 'Greece', '雅典', '', ''],
  'Copenhagen': ['🇩🇰', '丹麦', 'Denmark', '哥本哈根', '', ''],
  'Oslo': ['🇳🇴', '挪威', 'Norway', '奥斯陆', '', ''],
  'Reykjavik': ['🇮🇸', '冰岛', 'Iceland', '雷克雅未克', '', ''],
  'Tallinn': ['🇪🇪', '爱沙尼亚', 'Estonia', '塔林', '', ''],
  'Riga': ['🇱🇻', '拉脱维亚', 'Latvia', '里加', '', ''],
  'Vilnius': ['🇱🇹', '立陶宛', 'Lithuania', '维尔纽斯', '', ''],
  'Kyiv': ['🇺🇦', '乌克兰', 'Ukraine', '基辅', '', ''],
  'Kiev': ['🇺🇦', '乌克兰', 'Ukraine', '基辅', '', ''],
  'Chisinau': ['🇲🇩', '摩尔多瓦', 'Moldova', '基希讷乌', '', ''],
  'Belgrade': ['🇷🇸', '塞尔维亚', 'Serbia', '贝尔格莱德', '', ''],
  'Zagreb': ['🇭🇷', '克罗地亚', 'Croatia', '萨格勒布', '', ''],
  'Ljubljana': ['🇸🇮', '斯洛文尼亚', 'Slovenia', '卢布尔雅那', '', ''],
  'Bratislava': ['🇸🇰', '斯洛伐克', 'Slovakia', '布拉迪斯拉发', '', ''],
  'Saint Petersburg': ['🇷🇺', '俄罗斯', 'Russia', '圣彼得堡', '', ''],
  'Novosibirsk': ['🇷🇺', '俄罗斯', 'Russia', '新西伯利亚', '', ''],
  'Ankara': ['🇹🇷', '土耳其', 'Turkey', '安卡拉', '', ''],
  'Izmir': ['🇹🇷', '土耳其', 'Turkey', '伊兹密尔', '', ''],
  'Bursa': ['🇹🇷', '土耳其', 'Turkey', '布尔萨', '', ''],
  'Dubai': ['🇦🇪', '阿联酋', 'United Arab Emirates', '迪拜', '', ''],
  'Doha': ['🇶🇦', '卡塔尔', 'Qatar', '多哈', '', ''],
  'Riyadh': ['🇸🇦', '沙特阿拉伯', 'Saudi Arabia', '利雅得', '', ''],
  'Tel Aviv': ['🇮🇱', '以色列', 'Israel', '特拉维夫', '', ''],
  'Cairo': ['🇪🇬', '埃及', 'Egypt', '开罗', '', ''],
  'Lagos': ['🇳🇬', '尼日利亚', 'Nigeria', '拉各斯', '', ''],
  'Nairobi': ['🇰🇪', '肯尼亚', 'Kenya', '内罗毕', '', ''],
  'Cape Town': ['🇿🇦', '南非', 'South Africa', '开普敦', '', ''],
  'Delhi': ['🇮🇳', '印度', 'India', '德里', '', ''],
  'Bangalore': ['🇮🇳', '印度', 'India', '班加罗尔', '', ''],
  'Chennai': ['🇮🇳', '印度', 'India', '钦奈', '', ''],
  'Hyderabad': ['🇮🇳', '印度', 'India', '海得拉巴', '', ''],
  'Pune': ['🇮🇳', '印度', 'India', '浦那', '', ''],
  'Kolkata': ['🇮🇳', '印度', 'India', '加尔各答', '', ''],
  'Lahore': ['🇵🇰', '巴基斯坦', 'Pakistan', '拉合尔', '', ''],
  'Dhaka': ['🇧🇩', '孟加拉国', 'Bangladesh', '达卡', '', ''],
  'Bangkok': ['🇹🇭', '泰国', 'Thailand', '曼谷', '', ''],
  'Kuala Lumpur': ['🇲🇾', '马来西亚', 'Malaysia', '吉隆坡', '', ''],
  'Jakarta': ['🇮🇩', '印度尼西亚', 'Indonesia', '雅加达', '', ''],
  'Manila': ['🇵🇭', '菲律宾', 'Philippines', '马尼拉', '', ''],
  'Ho Chi Minh': ['🇻🇳', '越南', 'Vietnam', '胡志明市', '', ''],
  'Hanoi': ['🇻🇳', '越南', 'Vietnam', '河内', '', ''],
  'Shanghai': ['🇨🇳', '中国', 'China', '上海', '', ''],
  'Beijing': ['🇨🇳', '中国', 'China', '北京', '', ''],
  'Shenzhen': ['🇨🇳', '中国', 'China', '深圳', '', ''],
  'Guangzhou': ['🇨🇳', '中国', 'China', '广州', '', ''],
  'Chengdu': ['🇨🇳', '中国', 'China', '成都', '', ''],
  'Wuhan': ['🇨🇳', '中国', 'China', '武汉', '', ''],
  'Nanjing': ['🇨🇳', '中国', 'China', '南京', '', ''],
  'Hangzhou': ['🇨🇳', '中国', 'China', '杭州', '', ''],
  'Macau': ['🇲🇴', '澳门', 'Macau', '澳门', '', ''],
  'Taichung': ['🇹🇼', '台湾', 'Taiwan', '台中', '', ''],
  'Kaohsiung': ['🇹🇼', '台湾', 'Taiwan', '高雄', '', ''],
  'Busan': ['🇰🇷', '韩国', 'South Korea', '釜山', '', ''],
  'Nagoya': ['🇯🇵', '日本', 'Japan', '名古屋', '', ''],
  'Fukuoka': ['🇯🇵', '日本', 'Japan', '福冈', '', ''],
  'Perth': ['🇦🇺', '澳大利亚', 'Australia', '珀斯', '', ''],
  'Brisbane': ['🇦🇺', '澳大利亚', 'Australia', '布里斯班', '', ''],
  'Adelaide': ['🇦🇺', '澳大利亚', 'Australia', '阿德莱德', '', ''],
  'Canberra': ['🇦🇺', '澳大利亚', 'Australia', '堪培拉', '', ''],
  'Wellington': ['🇳🇿', '新西兰', 'New Zealand', '惠灵顿', '', ''],
  'Christchurch': ['🇳🇿', '新西兰', 'New Zealand', '基督城', '', ''],
  'Almaty': ['🇰🇿', '哈萨克斯坦', 'Kazakhstan', '阿拉木图', '', ''],
  'Tbilisi': ['🇬🇪', '格鲁吉亚', 'Georgia', '第比利斯', '', ''],
  'Yerevan': ['🇦🇲', '亚美尼亚', 'Armenia', '埃里温', '', ''],
  'Baku': ['🇦🇿', '阿塞拜疆', 'Azerbaijan', '巴库', '', ''],
  'Tashkent': ['🇺🇿', '乌兹别克斯坦', 'Uzbekistan', '塔什干', '', ''],
  'Colombo': ['🇱🇰', '斯里兰卡', 'Sri Lanka', '科伦坡', '', ''],
  'Kathmandu': ['🇳🇵', '尼泊尔', 'Nepal', '加德满都', '', ''],
  'Ulaanbaatar': ['🇲🇳', '蒙古', 'Mongolia', '乌兰巴托', '', ''],
};
const LOC_CODE = {'LAX':'Los Angeles', 'NYC':'New York', 'SJC':'San Jose', 'SEA':'Seattle', 'CHI':'Chicago', 'DAL':'Dallas', 'MIA':'Miami', 'PDX':'Portland', 'SLC':'Salt Lake', 'TPA':'Tampa', 'DTW':'Detroit', 'ASH':'Ashburn', 'ATL':'Atlanta', 'BUF':'Buffalo', 'PHX':'Phoenix', 'HKG':'Hong Kong', 'TYO':'Tokyo', 'SIN':'Singapore', 'SYD':'Sydney', 'SEO':'Seoul', 'OSA':'Osaka', 'TPE':'Taipei', 'BOM':'Mumbai', 'LON':'London', 'FRA':'Frankfurt', 'AMS':'Amsterdam', 'PAR':'Paris', 'DUS':'Dusseldorf', 'SOF':'Sofia', 'MOW':'Moscow', 'TOR':'Toronto', 'MTL':'Montreal', 'VAN':'Vancouver', 'MEL':'Melbourne', 'AKL':'Auckland', 'JNB':'Johannesburg', 'HEL':'Helsinki', 'STO':'Stockholm', 'ZRH':'Zurich', 'VIE':'Vienna', 'FKS':'Falkenstein', 'DEN':'Denver', 'LAS':'Las Vegas', 'HOU':'Houston', 'SFO':'San Francisco', 'SAN':'San Diego', 'SMF':'Sacramento', 'BOS':'Boston', 'IAD':'Washington', 'PHL':'Philadelphia', 'PIT':'Pittsburgh', 'CLT':'Charlotte', 'RDU':'Raleigh', 'BNA':'Nashville', 'MEM':'Memphis', 'MCI':'Kansas City', 'STL':'St Louis', 'MSP':'Minneapolis', 'MKE':'Milwaukee', 'CLE':'Cleveland', 'CMH':'Columbus', 'CVG':'Cincinnati', 'IND':'Indianapolis', 'TUS':'Tucson', 'ABQ':'Albuquerque', 'SLC':'Salt Lake City', 'BOI':'Boise', 'RNO':'Reno', 'HNL':'Honolulu', 'ANC':'Anchorage', 'JAX':'Jacksonville', 'MCO':'Orlando', 'MSY':'New Orleans', 'OKC':'Oklahoma City', 'AUS':'Austin', 'SAT':'San Antonio', 'ELP':'El Paso', 'GEG':'Spokane', 'YYC':'Calgary', 'YEG':'Edmonton', 'YOW':'Ottawa', 'YWG':'Winnipeg', 'YQB':'Quebec City', 'MEX':'Mexico City', 'GRU':'Sao Paulo', 'SCL':'Santiago', 'EZE':'Buenos Aires', 'BOG':'Bogota', 'LIM':'Lima', 'MAN':'Manchester', 'BHX':'Birmingham', 'EDI':'Edinburgh', 'GLA':'Glasgow', 'CWL':'Cardiff', 'BER':'Berlin', 'MUC':'Munich', 'HAM':'Hamburg', 'NUE':'Nuremberg', 'STR':'Stuttgart', 'CGN':'Cologne', 'DTM':'Dortmund', 'RTM':'Rotterdam', 'BRU':'Brussels', 'LUX':'Luxembourg', 'MRS':'Marseille', 'LYS':'Lyon', 'SXB':'Strasbourg', 'MAD':'Madrid', 'BCN':'Barcelona', 'LIS':'Lisbon', 'MXP':'Milan', 'FCO':'Rome', 'WAW':'Warsaw', 'KRK':'Krakow', 'PRG':'Prague', 'BUD':'Budapest', 'OTP':'Bucharest', 'ATH':'Athens', 'CPH':'Copenhagen', 'OSL':'Oslo', 'KEF':'Reykjavik', 'TLL':'Tallinn', 'RIX':'Riga', 'VNO':'Vilnius', 'KBP':'Kyiv', 'KIV':'Chisinau', 'BEG':'Belgrade', 'ZAG':'Zagreb', 'LJU':'Ljubljana', 'BTS':'Bratislava', 'LED':'Saint Petersburg', 'OVB':'Novosibirsk', 'ESB':'Ankara', 'ADB':'Izmir', 'DXB':'Dubai', 'DOH':'Doha', 'RUH':'Riyadh', 'TLV':'Tel Aviv', 'CAI':'Cairo', 'LOS':'Lagos', 'NBO':'Nairobi', 'CPT':'Cape Town', 'DEL':'Delhi', 'BLR':'Bangalore', 'MAA':'Chennai', 'HYD':'Hyderabad', 'PNQ':'Pune', 'CCU':'Kolkata', 'LHE':'Lahore', 'DAC':'Dhaka', 'BKK':'Bangkok', 'KUL':'Kuala Lumpur', 'CGK':'Jakarta', 'MNL':'Manila', 'SGN':'Ho Chi Minh', 'HAN':'Hanoi', 'SHA':'Shanghai', 'PEK':'Beijing', 'SZX':'Shenzhen', 'CAN':'Guangzhou', 'CTU':'Chengdu', 'WUH':'Wuhan', 'NKG':'Nanjing', 'HGH':'Hangzhou', 'MFM':'Macau', 'RMQ':'Taichung', 'KHH':'Kaohsiung', 'PUS':'Busan', 'NGO':'Nagoya', 'FUK':'Fukuoka', 'PER':'Perth', 'BNE':'Brisbane', 'ADL':'Adelaide', 'CBR':'Canberra', 'WLG':'Wellington', 'CHC':'Christchurch', 'ALA':'Almaty', 'TBS':'Tbilisi', 'EVN':'Yerevan', 'GYD':'Baku', 'TAS':'Tashkent', 'CMB':'Colombo', 'KTM':'Kathmandu', 'UBN':'Ulaanbaatar'};

// Auto-recognition: normalize a raw location string and match it against
// the library — case/diacritics-insensitive, strips ", AZ" / ", USA" /
// "(...)" suffixes, understands airport codes (PHX) and common aliases.
// Returns [canonicalCity, LOC_CITY entry] or null when truly unknown.
const LOC_ALIAS = {'nyc':'New York','la':'Los Angeles','sf':'San Francisco','hk':'Hong Kong','sg':'Singapore','kl':'Kuala Lumpur','saopaulo':'Sao Paulo','st.louis':'St Louis','saintlouis':'St Louis','saltlakecity':'Salt Lake','washingtondc':'Washington','dc':'Washington','hongkong':'Hong Kong','newyorkcity':'New York'};
function locNorm(s){return String(s||'').normalize('NFD').replace(/[\u0300-\u036f]/g,'').toLowerCase().replace(/[^a-z0-9\u4e00-\u9fff]+/g,'');}
const LOC_BY_NORM = (()=>{const m={};for(const [en,e] of Object.entries(LOC_CITY)){m[locNorm(en)]=[en,e];if(e[3])m[locNorm(e[3])]=[en,e];}return m;})();
function locInfo(city){
  if(!city) return null;
  if(LOC_CITY[city]) return [city, LOC_CITY[city]];
  let raw=String(city).trim().replace(/\([^)]*\)/g,'').trim();
  // "Phoenix, AZ" / "Phoenix, Arizona, USA" -> try progressively shorter
  const parts=raw.split(',').map(x=>x.trim()).filter(Boolean);
  for(let i=parts.length;i>=1;i--){
    const cand=parts.slice(0,i).join(' ');
    const hit=LOC_BY_NORM[locNorm(cand)];
    if(hit) return hit;
    const code=LOC_CODE[cand.toUpperCase()];
    if(code && LOC_CITY[code]) return [code, LOC_CITY[code]];
    const alias=LOC_ALIAS[locNorm(cand)];
    if(alias && LOC_CITY[alias]) return [alias, LOC_CITY[alias]];
  }
  return null;
}
// Extra datacenter cities beyond the scraper's knownCities: display
// library only, so a LET/scrape location like "Houston" or "Berlin"
// automatically gets its flag + country without a manual LOC_CITY
// entry per incident. [flag, country zh, country en, city zh, '', '']
const LOC_EXTRA = {
  'Houston': ['🇺🇸','美国','United States','休斯敦','',''], 'Denver': ['🇺🇸','美国','United States','丹佛','',''],
  'Las Vegas': ['🇺🇸','美国','United States','拉斯维加斯','',''], 'San Francisco': ['🇺🇸','美国','United States','旧金山','',''],
  'San Diego': ['🇺🇸','美国','United States','圣迭戈','',''], 'Sacramento': ['🇺🇸','美国','United States','萨克拉门托','',''],
  'Fremont': ['🇺🇸','美国','United States','弗里蒙特','',''], 'Tucson': ['🇺🇸','美国','United States','图森','',''],
  'Albuquerque': ['🇺🇸','美国','United States','阿尔伯克基','',''], 'Kansas City': ['🇺🇸','美国','United States','堪萨斯城','',''],
  'St Louis': ['🇺🇸','美国','United States','圣路易斯','',''], 'Minneapolis': ['🇺🇸','美国','United States','明尼阿波利斯','',''],
  'Nashville': ['🇺🇸','美国','United States','纳什维尔','',''], 'Charlotte': ['🇺🇸','美国','United States','夏洛特','',''],
  'Raleigh': ['🇺🇸','美国','United States','罗利','',''], 'Orlando': ['🇺🇸','美国','United States','奥兰多','',''],
  'Jacksonville': ['🇺🇸','美国','United States','杰克逊维尔','',''], 'Baltimore': ['🇺🇸','美国','United States','巴尔的摩','',''],
  'Philadelphia': ['🇺🇸','美国','United States','费城','',''], 'Pittsburgh': ['🇺🇸','美国','United States','匹兹堡','',''],
  'Boston': ['🇺🇸','美国','United States','波士顿','',''], 'Washington': ['🇺🇸','美国','United States','华盛顿','',''],
  'Richmond': ['🇺🇸','美国','United States','里士满','',''], 'Columbus': ['🇺🇸','美国','United States','哥伦布','',''],
  'Cleveland': ['🇺🇸','美国','United States','克利夫兰','',''], 'Cincinnati': ['🇺🇸','美国','United States','辛辛那提','',''],
  'Indianapolis': ['🇺🇸','美国','United States','印第安纳波利斯','',''], 'Milwaukee': ['🇺🇸','美国','United States','密尔沃基','',''],
  'Omaha': ['🇺🇸','美国','United States','奥马哈','',''], 'Oklahoma City': ['🇺🇸','美国','United States','俄克拉荷马城','',''],
  'New Orleans': ['🇺🇸','美国','United States','新奥尔良','',''], 'Memphis': ['🇺🇸','美国','United States','孟菲斯','',''],
  'Louisville': ['🇺🇸','美国','United States','路易斯维尔','',''], 'Anchorage': ['🇺🇸','美国','United States','安克雷奇','',''],
  'Honolulu': ['🇺🇸','美国','United States','檀香山','',''], 'Boise': ['🇺🇸','美国','United States','博伊西','',''],
  'Reno': ['🇺🇸','美国','United States','里诺','',''], 'Austin': ['🇺🇸','美国','United States','奥斯汀','',''],
  'San Antonio': ['🇺🇸','美国','United States','圣安东尼奥','',''], 'Fort Worth': ['🇺🇸','美国','United States','沃思堡','',''],
  'El Paso': ['🇺🇸','美国','United States','埃尔帕索','',''], 'Virginia Beach': ['🇺🇸','美国','United States','弗吉尼亚海滩','',''],
  'Colorado Springs': ['🇺🇸','美国','United States','科罗拉多斯普林斯','',''], 'Oakland': ['🇺🇸','美国','United States','奥克兰','',''],
  'Irvine': ['🇺🇸','美国','United States','尔湾','',''], 'Spokane': ['🇺🇸','美国','United States','斯波坎','',''],
  'Calgary': ['🇨🇦','加拿大','Canada','卡尔加里','',''], 'Edmonton': ['🇨🇦','加拿大','Canada','埃德蒙顿','',''],
  'Ottawa': ['🇨🇦','加拿大','Canada','渥太华','',''], 'Quebec City': ['🇨🇦','加拿大','Canada','魁北克城','',''],
  'Winnipeg': ['🇨🇦','加拿大','Canada','温尼伯','',''], 'Halifax': ['🇨🇦','加拿大','Canada','哈利法克斯','',''],
  'Berlin': ['🇩🇪','德国','Germany','柏林','',''], 'Munich': ['🇩🇪','德国','Germany','慕尼黑','',''],
  'Hamburg': ['🇩🇪','德国','Germany','汉堡','',''], 'Cologne': ['🇩🇪','德国','Germany','科隆','',''],
  'Nuremberg': ['🇩🇪','德国','Germany','纽伦堡','',''], 'Strasbourg': ['🇫🇷','法国','France','斯特拉斯堡','',''],
  'Marseille': ['🇫🇷','法国','France','马赛','',''], 'Lyon': ['🇫🇷','法国','France','里昂','',''],
  'Madrid': ['🇪🇸','西班牙','Spain','马德里','',''], 'Barcelona': ['🇪🇸','西班牙','Spain','巴塞罗那','',''],
  'Milan': ['🇮🇹','意大利','Italy','米兰','',''], 'Rome': ['🇮🇹','意大利','Italy','罗马','',''],
  'Warsaw': ['🇵🇱','波兰','Poland','华沙','',''], 'Prague': ['🇨🇿','捷克','Czechia','布拉格','',''],
  'Budapest': ['🇭🇺','匈牙利','Hungary','布达佩斯','',''], 'Bucharest': ['🇷🇴','罗马尼亚','Romania','布加勒斯特','',''],
  'Kyiv': ['🇺🇦','乌克兰','Ukraine','基辅','',''], 'Kiev': ['🇺🇦','乌克兰','Ukraine','基辅','',''],
  'Riga': ['🇱🇻','拉脱维亚','Latvia','里加','',''], 'Vilnius': ['🇱🇹','立陶宛','Lithuania','维尔纽斯','',''],
  'Tallinn': ['🇪🇪','爱沙尼亚','Estonia','塔林','',''], 'Copenhagen': ['🇩🇰','丹麦','Denmark','哥本哈根','',''],
  'Oslo': ['🇳🇴','挪威','Norway','奥斯陆','',''], 'Gothenburg': ['🇸🇪','瑞典','Sweden','哥德堡','',''],
  'Brussels': ['🇧🇪','比利时','Belgium','布鲁塞尔','',''], 'Luxembourg': ['🇱🇺','卢森堡','Luxembourg','卢森堡','',''],
  'Geneva': ['🇨🇭','瑞士','Switzerland','日内瓦','',''], 'Bratislava': ['🇸🇰','斯洛伐克','Slovakia','布拉迪斯拉发','',''],
  'Ljubljana': ['🇸🇮','斯洛文尼亚','Slovenia','卢布尔雅那','',''], 'Zagreb': ['🇭🇷','克罗地亚','Croatia','萨格勒布','',''],
  'Belgrade': ['🇷🇸','塞尔维亚','Serbia','贝尔格莱德','',''], 'Athens': ['🇬🇷','希腊','Greece','雅典','',''],
  'Lisbon': ['🇵🇹','葡萄牙','Portugal','里斯本','',''], 'Porto': ['🇵🇹','葡萄牙','Portugal','波尔图','',''],
  'Manchester': ['🇬🇧','英国','United Kingdom','曼彻斯特','',''], 'Edinburgh': ['🇬🇧','英国','United Kingdom','爱丁堡','',''],
  'Beijing': ['🇨🇳','中国','China','北京','',''], 'Shanghai': ['🇨🇳','中国','China','上海','',''],
  'Guangzhou': ['🇨🇳','中国','China','广州','',''], 'Shenzhen': ['🇨🇳','中国','China','深圳','',''],
  'Chengdu': ['🇨🇳','中国','China','成都','',''], 'Hangzhou': ['🇨🇳','中国','China','杭州','',''],
  'Wuhan': ['🇨🇳','中国','China','武汉','',''], 'Nanjing': ['🇨🇳','中国','China','南京','',''],
  'Chongqing': ['🇨🇳','中国','China','重庆','',''], 'Bangkok': ['🇹🇭','泰国','Thailand','曼谷','',''],
  'Kuala Lumpur': ['🇲🇾','马来西亚','Malaysia','吉隆坡','',''], 'Jakarta': ['🇮🇩','印度尼西亚','Indonesia','雅加达','',''],
  'Manila': ['🇵🇭','菲律宾','Philippines','马尼拉','',''], 'Ho Chi Minh City': ['🇻🇳','越南','Vietnam','胡志明市','',''],
  'Hanoi': ['🇻🇳','越南','Vietnam','河内','',''], 'Delhi': ['🇮🇳','印度','India','德里','',''],
  'New Delhi': ['🇮🇳','印度','India','新德里','',''], 'Bangalore': ['🇮🇳','印度','India','班加罗尔','',''],
  'Bengaluru': ['🇮🇳','印度','India','班加罗尔','',''], 'Chennai': ['🇮🇳','印度','India','金奈','',''],
  'Hyderabad': ['🇮🇳','印度','India','海得拉巴','',''], 'Pune': ['🇮🇳','印度','India','浦那','',''],
  'Kolkata': ['🇮🇳','印度','India','加尔各答','',''], 'Dhaka': ['🇧🇩','孟加拉国','Bangladesh','达卡','',''],
  'Colombo': ['🇱🇰','斯里兰卡','Sri Lanka','科伦坡','',''], 'Kathmandu': ['🇳🇵','尼泊尔','Nepal','加德满都','',''],
  'Lahore': ['🇵🇰','巴基斯坦','Pakistan','拉合尔','',''], 'Islamabad': ['🇵🇰','巴基斯坦','Pakistan','伊斯兰堡','',''],
  'Dubai': ['🇦🇪','阿联酋','United Arab Emirates','迪拜','',''], 'Abu Dhabi': ['🇦🇪','阿联酋','United Arab Emirates','阿布扎比','',''],
  'Doha': ['🇶🇦','卡塔尔','Qatar','多哈','',''], 'Riyadh': ['🇸🇦','沙特阿拉伯','Saudi Arabia','利雅得','',''],
  'Jeddah': ['🇸🇦','沙特阿拉伯','Saudi Arabia','吉达','',''], 'Tel Aviv': ['🇮🇱','以色列','Israel','特拉维夫','',''],
  'Jerusalem': ['🇮🇱','以色列','Israel','耶路撒冷','',''], 'Ankara': ['🇹🇷','土耳其','Turkey','安卡拉','',''],
  'Izmir': ['🇹🇷','土耳其','Turkey','伊兹密尔','',''], 'Almaty': ['🇰🇿','哈萨克斯坦','Kazakhstan','阿拉木图','',''],
  'Tashkent': ['🇺🇿','乌兹别克斯坦','Uzbekistan','塔什干','',''], 'Bishkek': ['🇰🇬','吉尔吉斯斯坦','Kyrgyzstan','比什凯克','',''],
  'Tbilisi': ['🇬🇪','格鲁吉亚','Georgia','第比利斯','',''], 'Yerevan': ['🇦🇲','亚美尼亚','Armenia','埃里温','',''],
  'Baku': ['🇦🇿','阿塞拜疆','Azerbaijan','巴库','',''], 'Perth': ['🇦🇺','澳大利亚','Australia','珀斯','',''],
  'Brisbane': ['🇦🇺','澳大利亚','Australia','布里斯班','',''], 'Adelaide': ['🇦🇺','澳大利亚','Australia','阿德莱德','',''],
  'Canberra': ['🇦🇺','澳大利亚','Australia','堪培拉','',''], 'Wellington': ['🇳🇿','新西兰','New Zealand','惠灵顿','',''],
  'Christchurch': ['🇳🇿','新西兰','New Zealand','基督城','',''], 'Cape Town': ['🇿🇦','南非','South Africa','开普敦','',''],
  'Durban': ['🇿🇦','南非','South Africa','德班','',''], 'Cairo': ['🇪🇬','埃及','Egypt','开罗','',''],
  'Lagos': ['🇳🇬','尼日利亚','Nigeria','拉各斯','',''], 'Nairobi': ['🇰🇪','肯尼亚','Kenya','内罗毕','',''],
  'Accra': ['🇬🇭','加纳','Ghana','阿克拉','',''], 'Casablanca': ['🇲🇦','摩洛哥','Morocco','卡萨布兰卡','',''],
  'Sao Paulo': ['🇧🇷','巴西','Brazil','圣保罗','',''], 'Rio de Janeiro': ['🇧🇷','巴西','Brazil','里约热内卢','',''],
  'Buenos Aires': ['🇦🇷','阿根廷','Argentina','布宜诺斯艾利斯','',''], 'Santiago': ['🇨🇱','智利','Chile','圣地亚哥','',''],
  'Lima': ['🇵🇪','秘鲁','Peru','利马','',''], 'Bogota': ['🇨🇴','哥伦比亚','Colombia','波哥大','',''],
  'Mexico City': ['🇲🇽','墨西哥','Mexico','墨西哥城','',''], 'Guadalajara': ['🇲🇽','墨西哥','Mexico','瓜达拉哈拉','',''],
  'Panama City': ['🇵🇦','巴拿马','Panama','巴拿马城','',''], 'San Juan': ['🇵🇷','波多黎各','Puerto Rico','圣胡安','',''],
};
// Country name/code -> [flag, zh, en], for "City, Country" / "City (DE)"
// strings whose city is not in the library yet.
const LOC_COUNTRY = {};
[['US','🇺🇸','美国','United States'],['USA','🇺🇸','美国','United States'],['CA','🇨🇦','加拿大','Canada'],
 ['GB','🇬🇧','英国','United Kingdom'],['UK','🇬🇧','英国','United Kingdom'],['DE','🇩🇪','德国','Germany'],
 ['FR','🇫🇷','法国','France'],['NL','🇳🇱','荷兰','Netherlands'],['ES','🇪🇸','西班牙','Spain'],
 ['IT','🇮🇹','意大利','Italy'],['PL','🇵🇱','波兰','Poland'],['CZ','🇨🇿','捷克','Czechia'],
 ['AT','🇦🇹','奥地利','Austria'],['CH','🇨🇭','瑞士','Switzerland'],['SE','🇸🇪','瑞典','Sweden'],
 ['FI','🇫🇮','芬兰','Finland'],['NO','🇳🇴','挪威','Norway'],['DK','🇩🇰','丹麦','Denmark'],
 ['IE','🇮🇪','爱尔兰','Ireland'],['BE','🇧🇪','比利时','Belgium'],['PT','🇵🇹','葡萄牙','Portugal'],
 ['GR','🇬🇷','希腊','Greece'],['HU','🇭🇺','匈牙利','Hungary'],['RO','🇷🇴','罗马尼亚','Romania'],
 ['BG','🇧🇬','保加利亚','Bulgaria'],['HR','🇭🇷','克罗地亚','Croatia'],['RS','🇷🇸','塞尔维亚','Serbia'],
 ['UA','🇺🇦','乌克兰','Ukraine'],['RU','🇷🇺','俄罗斯','Russia'],['TR','🇹🇷','土耳其','Turkey'],
 ['HK','🇭🇰','香港','Hong Kong'],['TW','🇹🇼','台湾','Taiwan'],['CN','🇨🇳','中国','China'],
 ['JP','🇯🇵','日本','Japan'],['KR','🇰🇷','韩国','South Korea'],['SG','🇸🇬','新加坡','Singapore'],
 ['MY','🇲🇾','马来西亚','Malaysia'],['TH','🇹🇭','泰国','Thailand'],['VN','🇻🇳','越南','Vietnam'],
 ['ID','🇮🇩','印度尼西亚','Indonesia'],['PH','🇵🇭','菲律宾','Philippines'],['IN','🇮🇳','印度','India'],
 ['PK','🇵🇰','巴基斯坦','Pakistan'],['BD','🇧🇩','孟加拉国','Bangladesh'],['AE','🇦🇪','阿联酋','United Arab Emirates'],
 ['QA','🇶🇦','卡塔尔','Qatar'],['SA','🇸🇦','沙特阿拉伯','Saudi Arabia'],['IL','🇮🇱','以色列','Israel'],
 ['AU','🇦🇺','澳大利亚','Australia'],['NZ','🇳🇿','新西兰','New Zealand'],['ZA','🇿🇦','南非','South Africa'],
 ['EG','🇪🇬','埃及','Egypt'],['NG','🇳🇬','尼日利亚','Nigeria'],['KE','🇰🇪','肯尼亚','Kenya'],
 ['BR','🇧🇷','巴西','Brazil'],['AR','🇦🇷','阿根廷','Argentina'],['CL','🇨🇱','智利','Chile'],
 ['PE','🇵🇪','秘鲁','Peru'],['CO','🇨🇴','哥伦比亚','Colombia'],['MX','🇲🇽','墨西哥','Mexico'],
 ['PA','🇵🇦','巴拿马','Panama']].forEach(([code,flag,zh,en]) => {
  LOC_COUNTRY[code.toLowerCase()] = [flag,zh,en];
  LOC_COUNTRY[en.toLowerCase()] = [flag,zh,en];
  LOC_COUNTRY[zh] = [flag,zh,en];
});
// US state code/name suffix ("Phoenix, AZ") -> United States.
const LOC_US_STATE = {};
('AL Alaska AK Arizona AZ Arkansas AR California CA Colorado CO Connecticut CT Delaware DE Florida FL Georgia GA Hawaii HI Idaho ID Illinois IL Indiana IN Iowa IA Kansas KS Kentucky KY Louisiana LA Maine ME Maryland MD Massachusetts MA Michigan MI Minnesota MN Mississippi MS Missouri MO Montana MT Nebraska NE Nevada NV ' +
 'New Hampshire NH New Jersey NJ New Mexico NM New York NY North Carolina NC North Dakota ND Ohio OH Oklahoma OK Oregon OR Pennsylvania PA Rhode Island RI South Carolina SC South Dakota SD Tennessee TN Texas TX Utah UT Vermont VT Virginia VA Washington WA West Virginia WV Wisconsin WI Wyoming WY District of Columbia DC')
 .split(/(?=[A-Z][a-z]+(?: [A-Z][a-z]+)* [A-Z]{2}(?: |$))| /).filter(Boolean)
 .forEach(tok => { LOC_US_STATE[tok.toLowerCase()] = true; });
// Datacenter/airport codes and common aliases -> canonical city.
const LOC_ALIAS_ALL = {phx:'Phoenix',lax:'Los Angeles',nyc:'New York',sjc:'San Jose',sea:'Seattle',chi:'Chicago',ord:'Chicago',dal:'Dallas',dfw:'Dallas',mia:'Miami',pdx:'Portland',slc:'Salt Lake','salt lake city':'Salt Lake',tpa:'Tampa',dtw:'Detroit',ash:'Ashburn',iad:'Ashburn',atl:'Atlanta',buf:'Buffalo',hkg:'Hong Kong',tyo:'Tokyo',nrt:'Tokyo',hnd:'Tokyo',sin:'Singapore',syd:'Sydney',icn:'Seoul',sel:'Seoul',osa:'Osaka',kix:'Osaka',tpe:'Taipei',bom:'Mumbai',lon:'London',lhr:'London',fra:'Frankfurt',ams:'Amsterdam',par:'Paris',cdg:'Paris',dus:'Dusseldorf',sof:'Sofia',mow:'Moscow',yyz:'Toronto',tor:'Toronto',yul:'Montreal',yvr:'Vancouver',mel:'Melbourne',akl:'Auckland',jnb:'Johannesburg',hel:'Helsinki',sto:'Stockholm',arn:'Stockholm',zrh:'Zurich',vie:'Vienna',ist:'Istanbul',khi:'Karachi',dub:'Dublin',ber:'Berlin',muc:'Munich',ham:'Hamburg',mad:'Madrid',bcn:'Barcelona',mxp:'Milan',mil:'Milan',fco:'Rome',waw:'Warsaw',prg:'Prague',bud:'Budapest',otp:'Bucharest',kbp:'Kyiv',rix:'Riga',vno:'Vilnius',tll:'Tallinn',cph:'Copenhagen',osl:'Oslo',bru:'Brussels',gva:'Geneva',bts:'Bratislava',zag:'Zagreb',beg:'Belgrade',ath:'Athens',lis:'Lisbon',man:'Manchester',pek:'Beijing',pvg:'Shanghai',can:'Guangzhou',szx:'Shenzhen',bkk:'Bangkok',kul:'Kuala Lumpur',cgk:'Jakarta',mnl:'Manila',sgn:'Ho Chi Minh City',han:'Hanoi',del:'Delhi',blr:'Bangalore',maa:'Chennai',hyd:'Hyderabad',pnq:'Pune',ccu:'Kolkata',dac:'Dhaka',cmb:'Colombo',ktm:'Kathmandu',lhe:'Lahore',isb:'Islamabad',dxb:'Dubai',auh:'Abu Dhabi',doh:'Doha',ruh:'Riyadh',jed:'Jeddah',tlv:'Tel Aviv',ank:'Ankara',ala:'Almaty',tas:'Tashkent',fru:'Bishkek',tbs:'Tbilisi',evn:'Yerevan',gyd:'Baku',per:'Perth',bne:'Brisbane',adl:'Adelaide',cbr:'Canberra',wlg:'Wellington',cpt:'Cape Town',dur:'Durban',cai:'Cairo',los:'Lagos',nbo:'Nairobi',acc:'Accra',cmn:'Casablanca',gru:'Sao Paulo',gig:'Rio de Janeiro',eze:'Buenos Aires',scl:'Santiago',lim:'Lima',bog:'Bogota',mex:'Mexico City',pty:'Panama City',hou:'Houston',iah:'Houston',den:'Denver',las:'Las Vegas',sfo:'San Francisco',san:'San Diego',smf:'Sacramento',tus:'Tucson',abq:'Albuquerque',mci:'Kansas City',stl:'St Louis',msp:'Minneapolis',bna:'Nashville',clt:'Charlotte',rdu:'Raleigh',mco:'Orlando',jax:'Jacksonville',bwi:'Baltimore',phl:'Philadelphia',pit:'Pittsburgh',bos:'Boston',was:'Washington',dca:'Washington',ric:'Richmond',cmh:'Columbus',cle:'Cleveland',cvg:'Cincinnati',ind:'Indianapolis',mke:'Milwaukee',oma:'Omaha',okc:'Oklahoma City',msy:'New Orleans',mem:'Memphis',sdf:'Louisville',anc:'Anchorage',hnl:'Honolulu',boi:'Boise',rno:'Reno',aus:'Austin',sat:'San Antonio',elp:'El Paso',orf:'Virginia Beach',cos:'Colorado Springs',oak:'Oakland',sna:'Irvine',geg:'Spokane',yyc:'Calgary',yeg:'Edmonton',yow:'Ottawa',ywg:'Winnipeg',yhz:'Halifax'};
function locNorm2(s) {
  return String(s == null ? '' : s).replace(/ı/g,'i').replace(/ß/g,'ss').replace(/ø/g,'o').replace(/æ/g,'ae').replace(/đ/g,'d').normalize('NFD').replace(/[̀-ͯ]/g, '')
    .toLowerCase().replace(/[^a-z0-9一-鿿]+/g, ' ').trim();
}
const LOC_INDEX = {};
[LOC_EXTRA, LOC_CITY].forEach(map => Object.entries(map).forEach(([en, e]) => {
  LOC_INDEX[locNorm2(en)] = {city: en, e};
  if (e[3]) LOC_INDEX[locNorm2(e[3])] = {city: en, e};
}));
// resolveLoc auto-matches a raw location string against the library:
// exact/Chinese name, any case, diacritics (Aydın), datacenter code
// (PHX), "Phoenix, AZ" / "Phoenix, Arizona" / "Phoenix, United States"
// / "Phoenix (US)" suffixes, and unknown cities with a recognized
// country/state suffix. Returns {city, e} or null.
function resolveLoc(raw) {
  if (raw == null) return null;
  let s = String(raw).replace(/[\u{1F1E6}-\u{1F1FF}]/gu, '').trim();
  if (!s) return null;
  const parts = s.split(/[,，]/).map(x => x.trim()).filter(Boolean);
  const head = (parts[0] || s).replace(/\([^)]*\)\s*$/, '').trim();
  const paren = (s.match(/\(([^)]*)\)\s*$/) || [])[1] || '';
  const lookup = v => LOC_INDEX[locNorm2(v)] || (LOC_ALIAS_ALL[locNorm2(v)] ? LOC_INDEX[locNorm2(LOC_ALIAS_ALL[locNorm2(v)])] : null);
  let hit = lookup(head) || lookup(s.replace(/\([^)]*\)\s*$/, ''));
  if (hit) return hit;
  // Trailing country/state words without a comma: "Phoenix Arizona".
  const words = head.split(/\s+/);
  for (let n = Math.min(3, words.length - 1); n >= 1; n--) {
    const tail = words.slice(-n).join(' ');
    const rest = words.slice(0, -n).join(' ');
    hit = lookup(rest);
    if (hit) return hit;
    const c = LOC_COUNTRY[tail.toLowerCase()] || LOC_COUNTRY[tail];
    if (c) return {city: rest, e: [c[0], c[1], c[2], rest, '', '']};
    if (LOC_US_STATE[tail.toLowerCase()]) return {city: rest, e: ['🇺🇸', '美国', 'United States', rest, '', '']};
  }
  // Unknown city, recognized suffix: still flag + country.
  for (const suf of [...parts.slice(1), paren]) {
    if (!suf) continue;
    const c = LOC_COUNTRY[suf.toLowerCase()] || LOC_COUNTRY[suf];
    if (c) return {city: head, e: [c[0], c[1], c[2], head, '', '']};
    if (LOC_US_STATE[suf.toLowerCase()]) return {city: head, e: ['🇺🇸', '美国', 'United States', head, '', '']};
  }
  return null;
}
// One location with country + flag in the current UI language:
// zh -> "🇺🇸美国 洛杉矶", other languages -> "🇺🇸 United States Los Angeles".
// Unknown city -> the city name as-is.
function formatLocation(city) {
  const r = resolveLoc(city);
  if (!r) return city;
  const e = r.e;
  if (LANG === 'zh') return `${e[0]}${e[1]} ${e[3] || r.city}`;
  return `${e[0]} ${e[2]} ${r.city}`;
}
// Full hierarchy for the detail page: country + state + city.
// zh -> "🇺🇸美国 加利福尼亚 洛杉矶", other languages ->
// "🇺🇸 United States California Los Angeles". No state -> same as
// formatLocation. Unknown city -> the city name as-is.
function formatLocationFull(city) {
  const r = resolveLoc(city);
  if (!r) return city;
  const e = r.e;
  if (LANG === 'zh') return e[4] ? `${e[0]}${e[1]} ${e[4]} ${e[3] || r.city}` : `${e[0]}${e[1]} ${e[3] || r.city}`;
  return e[5] ? `${e[0]} ${e[2]} ${e[5]} ${r.city}` : `${e[0]} ${e[2]} ${r.city}`;
}
// Grouped locations: consecutive cities in the same country carry
// the flag + country only once — "🇺🇸美国 洛杉矶、芝加哥、达拉斯、
// 西雅图"; a different country starts a new flag + country group.
// full=true keeps the state on detail-page chips.
function formatLocGrouped(list, full) {
  let prevCountry = null;
  return (list || []).map(city => {
    const r = resolveLoc(city);
    if (!r) { prevCountry = null; return city; }
    const e = r.e;
    const same = e[2] === prevCountry;
    prevCountry = e[2];
    if (!same) return full ? formatLocationFull(city) : formatLocation(city);
    if (LANG === 'zh') return full && e[4] ? `${e[4]} ${e[3] || r.city}` : (e[3] || r.city);
    return full && e[5] ? `${e[5]} ${r.city}` : r.city;
  });
}
// Card/table summary: up to 4 locations grouped by country, then
// "等 N 个" for any remainder.
function locSummary(locs) {
  const list = locs || [];
  if (!list.length) return '—';
  let out = formatLocGrouped(list.slice(0, 4)).join('、');
  if (list.length > 4) out += ` ${t('locMore').replace('{n}', String(list.length - 4))}`;
  return out;
}
// All locations grouped by country — card tooltip / hover popover.
function locAll(locs) {
  const list = locs || [];
  if (!list.length) return '—';
  return formatLocGrouped(list).join('、');
}
// Card location line: exactly one line, ellipsis when it overflows;
// hover (desktop) / tap (mobile) reveals every location in a tooltip.
function locLineHtml(p) {
  const all = locAll(p.locations);
  return `<div class="locs locs-wrap" tabindex="0" role="button" aria-label="${esc(t('locations'))}: ${esc(all)}" data-loc-tip="${esc(t('locations'))}: ${esc(all)}"><span class="locs-one">${esc(t('locations'))}: ${esc(locSummary(p.locations))}</span></div>`;
}

// ---------------- api ----------------
function token() { return localStorage.getItem('sim_token') || ''; }
async function api(path, opts = {}) {
  const headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) };
  const tk = token();
  if (tk) headers.Authorization = 'Bearer ' + tk;
  const res = await fetch(path, { ...opts, headers });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || 'request_failed');
    err.code = data.error; err.status = res.status; err.data = data;
    throw err;
  }
  return data;
}
// applySiteBrand: header logo + site name from /api/config (admin-editable).
function syncHeaderHeight() {
  const h = document.querySelector('header.site');
  if (h) document.documentElement.style.setProperty('--header-h', h.offsetHeight + 'px');
}
window.addEventListener('resize', syncHeaderHeight);
function applySiteBrand() {
  const c = state.config || {};
  const name = c.siteName || 'NodeAtlas';
  const logo = c.siteLogo || '';
  const img = document.getElementById('siteLogoImg');
  if (img) {
    if (logo) { img.src = logo; img.style.display = ''; }
    else { img.style.display = 'none'; }
  }
  const nameEl = document.getElementById('siteNameText');
  if (nameEl) { nameEl.textContent = name; if (c.siteNameSize) nameEl.style.fontSize = c.siteNameSize + 'px'; }
  if (img && c.siteLogoSize) img.style.height = c.siteLogoSize + 'px';
  document.title = name + ' — VPS Deals & Stock Monitor';
  syncHeaderHeight();
}

async function loadConfig() {
  if (state.config) return state.config;
  state.config = await api('/api/config');
  return state.config;
}
async function loadMe() {
  if (!token()) return null;
  try {
    const d = await api('/api/auth/me');
    state.user = d.user;
    return d.user;
  } catch { localStorage.removeItem('sim_token'); return null; }
}
function setUser(u, tk) {
  state.user = u;
  if (tk) localStorage.setItem('sim_token', tk);
  renderAuthLinks();
}
async function logout() {
  try { await api('/api/auth/logout', { method: 'POST' }); } catch {}
  localStorage.removeItem('sim_token');
  state.user = null;
  renderAuthLinks();
  navigate('/');
  route();
}

// ---------------- header / nav ----------------
// Header account menu: logged-in users see their account name (name, or
// email when no name is set) with a dropdown of account functions. Click
// toggles (not hover) so it works on touch screens; an outside click or
// Escape closes it. The document-level closers are bound once, because
// renderAuthLinks() re-runs on every route/language change.
let accountMenuDocBound = false;
function closeAccountMenu() {
  const menu = document.querySelector('.account-menu.open');
  if (!menu) return;
  menu.classList.remove('open');
  const btn = menu.querySelector('.account-btn');
  if (btn) btn.setAttribute('aria-expanded', 'false');
}
function renderAuthLinks() {
  // Login area placement: logged-out users see 登录 / 注册 in the header,
  // after the theme selector. Logged-in users see their account name (with
  // its dropdown) on the nav-tags row, right-aligned — not in the header.
  // Logout restores the header login button (logout() re-renders here).
  const headerEl = document.getElementById('authLinks');
  const navEl = document.getElementById('navAuthLinks');
  if (!headerEl || !navEl) return;
  if (state.user) {
    headerEl.innerHTML = '';
    const el = navEl;
    el.innerHTML = `<div class="account-menu">
      <button class="btn small account-btn" id="accountBtn" type="button" aria-haspopup="true" aria-expanded="false">
        <span class="account-name">${esc(state.user.name || state.user.email)}</span><span class="caret">▾</span>
      </button>
      <div class="account-dropdown" id="accountDropdown" role="menu">
        <a href="/account" role="menuitem">${esc(t('myAccount'))}</a>
        <a href="/account?section=notifications" role="menuitem">${esc(t('myAlerts'))}</a>
        <a href="/account?section=subscriptions" role="menuitem">${esc(t('subscriptionManage'))}</a>
        <a href="/account?section=bindings" role="menuitem">${esc(t('bindMethods'))}</a>
        <a href="/compare" role="menuitem">${esc(t('compare'))}</a>
        <a href="/account?section=password" role="menuitem">${esc(t('changePassword'))}</a>
        ${state.user.is_admin ? `<a href="/admin" role="menuitem">${esc(t('admin'))}</a>` : ''}
        <div class="menu-sep"></div>
        <button type="button" id="logoutBtn" role="menuitem">${esc(t('logout'))}</button>
      </div>
    </div>`;
    const btn = document.getElementById('accountBtn');
    btn.onclick = (e) => {
      e.stopPropagation();
      const menu = btn.closest('.account-menu');
      const open = menu.classList.toggle('open');
      btn.setAttribute('aria-expanded', open ? 'true' : 'false');
    };
    document.getElementById('logoutBtn').onclick = logout;
    if (!accountMenuDocBound) {
      accountMenuDocBound = true;
      document.addEventListener('click', (e) => {
        if (!e.target.closest('.account-menu')) closeAccountMenu();
      });
      document.addEventListener('keydown', (e) => {
        if (e.key === 'Escape') closeAccountMenu();
      });
    }
  } else {
    navEl.innerHTML = '';
    const el = headerEl;
    el.innerHTML = `<a class="btn small" href="/login">${esc(t('login'))}</a>
      <a class="btn small primary" href="/register">${esc(t('register'))}</a>`;
  }
}
async function renderNav() {
  const nav = document.getElementById('mainNav');
  // '管理' lives in the account-name dropdown now (renderAuthLinks), and
  // kind 'subscriptions' items (e.g. 我的提醒) too — neither belongs in
  // the top nav, even when a stored nav_tags list still contains one.
  // Display order is fixed: 首页 first, then the topic tags in stored
  // order, then 商家 / 排行 (in stored order) — providers and ranking
  // always come after the tags, whatever order the stored list has.
  // Array.sort is stable, so the stored order is kept within each group.
  const tags = (await loadNavTags()).filter(t => t.kind !== 'subscriptions' && t.kind !== 'admin' && tagHref(t) !== '/about');
  const rank = (t) => t.kind === 'home' ? 0 : t.kind === 'topic' ? 1 : 2;
  tags.sort((a, b) => rank(a) - rank(b));
  if (!tags.length) return;
  const h = location.pathname.replace(/^\//, '');
  const isActive = (tag) => {
    const href = tagHref(tag).replace(/^\//, '');
    if (tag.kind === 'home') return h === '';
    return h === href || h.startsWith(href + '/');
  };
  nav.innerHTML = tags.map(tag =>
    `<a href="${tagHref(tag)}" class="${isActive(tag) ? 'active' : ''}">${esc(tagLabel(tag))}</a>`).join('')
    + `<a href="/datacenters" class="${h === 'datacenters' ? 'active' : ''}">数据中心</a>`;
}
// Header icon menus (language / theme): an icon button with a dropdown,
// same click-to-toggle behaviour as the account menu (outside click or
// Escape closes). The document-level closers are bound once, because
// route() re-runs the renderers on every navigation/language change.
let headerMenuDocBound = false;
function closeHeaderMenus() {
  document.querySelectorAll('.header-menu.open').forEach((m) => {
    m.classList.remove('open');
    const b = m.querySelector('button');
    if (b) b.setAttribute('aria-expanded', 'false');
  });
}
function toggleHeaderMenu(id) {
  const menu = document.getElementById(id);
  if (!menu) return;
  const wasOpen = menu.classList.contains('open');
  closeHeaderMenus();
  if (!wasOpen) {
    menu.classList.add('open');
    menu.querySelector('button').setAttribute('aria-expanded', 'true');
  }
}
function bindHeaderMenuDocs() {
  if (headerMenuDocBound) return;
  headerMenuDocBound = true;
  document.addEventListener('click', (e) => {
    if (!e.target.closest('.header-menu')) closeHeaderMenus();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeHeaderMenus();
  });
}
function renderLangMenu() {
  const btn = document.getElementById('langBtn');
  const dd = document.getElementById('langDropdown');
  if (!btn || !dd) return;
  const saved = localStorage.getItem('sim_lang') || 'system';
  btn.innerHTML = ICONS.globe;
  btn.title = t('selectLang');
  btn.setAttribute('aria-label', t('selectLang'));
  const opts = [{ value: 'system', label: t('followSystemLang') }].concat(
    LANGS.map((l) => ({ value: l.code, label: l.label })));
  dd.innerHTML = opts.map((o) =>
    `<button type="button" role="menuitem" data-lang="${o.value}">${esc(o.label)}<span class="menu-check">${saved === o.value ? '✓' : ''}</span></button>`).join('');
  dd.querySelectorAll('button').forEach((b) => {
    b.onclick = () => {
      localStorage.setItem('sim_lang', b.dataset.lang);
      LANG = resolveLang();
      document.documentElement.lang = LANG;
      document.documentElement.dir = LANG === 'fa' ? 'rtl' : 'ltr';
      closeHeaderMenus();
      route(true);
    };
  });
  btn.onclick = (e) => { e.stopPropagation(); toggleHeaderMenu('langMenu'); };
  bindHeaderMenuDocs();
}
function applyTheme() {
  const saved = localStorage.getItem('sim_theme') || 'system';
  const root = document.documentElement;
  if (saved === 'light') root.setAttribute('data-theme', 'light');
  else if (saved === 'dark') root.setAttribute('data-theme', 'dark');
  else root.removeAttribute('data-theme');
}
function themeIcon() {
  const saved = localStorage.getItem('sim_theme') || 'system';
  if (saved === 'light') return ICONS.sun;
  if (saved === 'dark') return ICONS.moon;
  return ICONS.themeSystem;
}
function renderThemeMenu() {
  const btn = document.getElementById('themeBtn');
  const dd = document.getElementById('themeDropdown');
  if (!btn || !dd) return;
  const saved = localStorage.getItem('sim_theme') || 'system';
  btn.innerHTML = themeIcon();
  btn.title = t('theme');
  btn.setAttribute('aria-label', t('theme'));
  const opts = [
    { value: 'system', label: t('followSystem') },
    { value: 'light', label: t('themeLight') },
    { value: 'dark', label: t('themeDark') },
  ];
  dd.innerHTML = opts.map((o) =>
    `<button type="button" role="menuitem" data-theme="${o.value}">${esc(o.label)}<span class="menu-check">${saved === o.value ? '✓' : ''}</span></button>`).join('');
  dd.querySelectorAll('button').forEach((b) => {
    b.onclick = () => {
      localStorage.setItem('sim_theme', b.dataset.theme);
      applyTheme();
      closeHeaderMenus();
      renderThemeMenu();
    };
  });
  btn.onclick = (e) => { e.stopPropagation(); toggleHeaderMenu('themeMenu'); };
  applyTheme();
  bindHeaderMenuDocs();
}
function renderCurrencySel() {
  const sel = document.getElementById('currencySel');
  sel.value = state.currency;
  sel.onchange = () => {
    state.currency = sel.value;
    localStorage.setItem('sim_currency', sel.value);
    route(true);
  };
}
// Footer promotion links (admin-managed in Site Settings): enabled
// entries only, already sorted server-side; hidden when none configured.
function promoLinksHtml() {
  const links = ((state.config && state.config.promoLinks) || [])
    .filter(it => it && it.name && /^https?:\/\//i.test(it.url || ''));
  return `<div class="footer-col footer-promo">
      <h3>${esc(t('promoLinks'))}</h3>
      ${links.length ? `<ul class="${links.length > 4 ? 'footer-links-2col' : ''}">${links.map(it => `<li><a class="promo-link" href="${esc(it.url)}" target="_blank" rel="noopener sponsored">${it.logo ? `<img class="promo-logo" src="${esc(it.logo)}" alt="" onerror="this.outerHTML='<span class=\'promo-logo-fallback\'>${esc((it.name || '?')[0])}</span>'">` : `<span class="promo-logo-fallback">${esc((it.name || '?')[0])}</span>`}${esc(it.name)}</a></li>`).join('')}</ul>` : ''}
    </div>`;
}
function footerContactHtml() {
  const c = state.config || {};
  const email = String(c.footerEmail || '').trim();
  const tg = String(c.footerTelegram || '').trim();
  const gh = String(c.footerGithub || '').trim() || 'gugetang/NodeAtlas';
  const items = [`<li><a class="footer-contact-link" href="/messages"><span class="footer-ic footer-ic-msg">${ICONS.message}</span>${esc(t('leaveMessage'))}</a></li>`];
  if (email) items.push(`<li><a class="footer-contact-link" href="mailto:${esc(email)}"><span class="footer-ic footer-ic-mail">${ICONS.mail}</span>Email</a></li>`);
  if (tg) items.push(`<li><a class="footer-contact-link" href="${esc(tgUrl(tg))}" target="_blank" rel="noopener"><span class="footer-ic footer-ic-tg">${ICONS.tg}</span>Telegram</a></li>`);
  if (gh) { const ghUrl = /^https?:\/\//i.test(gh) ? gh : 'https://github.com/' + gh.replace(/^@/, ''); const ghLabel = gh.replace(/^https?:\/\/github\.com\//i, ''); items.push(`<li><a class="footer-contact-link" href="${esc(ghUrl)}" target="_blank" rel="noopener"><span class="footer-ic footer-ic-gh"><svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.58.11.79-.25.79-.55v-2.15c-3.2.7-3.87-1.36-3.87-1.36-.52-1.33-1.28-1.69-1.28-1.69-1.04-.71.08-.7.08-.7 1.15.08 1.76 1.19 1.76 1.19 1.03 1.76 2.69 1.25 3.35.96.1-.75.4-1.25.72-1.54-2.55-.29-5.23-1.28-5.23-5.68 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.17 1.18a11 11 0 0 1 5.78 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.41-2.69 5.38-5.25 1.28.41 1.03 1.54 0 1.11-.01 2.24 0 1.6 0 .3.21.51.79.55A11.51 11.51 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5z"/></svg></span>GitHub</a></li>`); }
  return `<div class="footer-col">
      <h3>${esc(t('coopFeedback'))}</h3>
      <ul>${items.join('')}</ul>
    </div>`;
}
function renderFooter() {
  const el = document.getElementById('footerInner');
  if (!el) return;
  el.innerHTML = `<div class="footer-col">
      <h3>${esc(t('about'))}</h3>
      <ul>
        <li><a href="/about">${esc(t('siteIntroLabel'))}</a></li>
        <li><a href="/copyright">${esc(t('copyrightNotice'))}</a></li>
        <li><a href="/privacy">${esc(t('privacy'))}</a></li>
        <li><a href="/changelog">${esc(t('changelog'))}</a></li>
      </ul>
    </div>
    ${footerContactHtml()}
    ${promoLinksHtml()}`;
  const bottom = document.getElementById('footerBottom');
  if (bottom) bottom.innerHTML = `© 2026 NodeAtlas · <a class="footer-github" href="https://github.com/gugetang/NodeAtlas" target="_blank" rel="noopener"><svg viewBox="0 0 24 24" width="15" height="15" fill="currentColor" aria-hidden="true"><path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.58.11.79-.25.79-.55v-2.15c-3.2.7-3.87-1.36-3.87-1.36-.52-1.33-1.28-1.69-1.28-1.69-1.04-.71.08-.7.08-.7 1.15.08 1.76 1.19 1.76 1.19 1.03 1.76 2.69 1.25 3.35.96.1-.75.4-1.25.72-1.54-2.55-.29-5.23-1.28-5.23-5.68 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.17 1.18a11 11 0 0 1 5.78 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.41-2.69 5.38-5.25 1.28.41 1.03 1.54 0 1.11-.01 2.24 0 1.6 0 .3.21.51.79.55A11.51 11.51 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5z"/></svg>GitHub</a>`;
}

// ---------------- router ----------------
function parseRoute() {
  const seg = location.pathname.split('/').filter(Boolean)
    .map(x => { try { return decodeURIComponent(x); } catch { return x; } });
  const query = new URLSearchParams(location.search);
  return { seg, query };
}
// Clean-path navigation (no hash): pushState + re-route.
function navigate(path) {
  if (location.pathname + location.search !== path) history.pushState(null, '', path);
  route();
}
// Legacy hash links (#/cooperation etc.) redirect to the clean path.
function redirectLegacyHash() {
  if (location.hash.startsWith('#/')) {
    history.replaceState(null, '', location.hash.slice(1));
    return true;
  }
  return false;
}
function bannerConfig() {
  const c = state.config || {};
  return {
    enabled: c.bannerEnabled !== false,
    autoplay: c.bannerAutoplay !== false,
    intervalMs: Math.max(2, Math.min(60, Number(c.bannerIntervalSeconds) || 5)) * 1000,
    slides: Array.isArray(c.bannerSlides) && c.bannerSlides.length ? c.bannerSlides.map(Number) : [1, 2, 3, 4, 5],
    items: heroSlideItems(c),
  };
}

// heroSlideItems returns the ordered homepage banner list: the configured
// banner_items when present, otherwise the legacy banner_slides numbers
// mapped to the built-in images. Pure function of the public config, so
// the homepage always shows banners in the saved list order.
function heroSlideItems(c) {
  const cfg = c || {};
  if (Array.isArray(cfg.bannerItems) && cfg.bannerItems.length) {
    return cfg.bannerItems.filter(it => it && it.image).map(it => ({
      image: String(it.image), title: String(it.title || ''), link: String(it.link || ''),
    }));
  }
  const slides = Array.isArray(cfg.bannerSlides) && cfg.bannerSlides.length ? cfg.bannerSlides.map(Number) : [1, 2, 3, 4, 5];
  return slides.map(n => ({ image: '/banner/banner' + n + '.jpg', title: '', link: '' }));
}

function updateHero(isHome) {
  const wrap = document.getElementById('homeHeroWrap');
  if (!wrap) return;
  const show = isHome && bannerConfig().enabled;
  wrap.hidden = !show;
  if (show) {
    document.getElementById('heroTitle').textContent = t('heroTitle');
    document.getElementById('heroSub').textContent = t('heroSub');
    initHeroCarousel();
  } else {
    stopHeroCarousel();
  }
}

// ---- banner carousel (5 server images, auto-scroll) ----
let heroTimer = null;
let heroIndex = 0;
let heroTouchX = null;
function heroSlides() { return Array.from(document.querySelectorAll('#heroCarousel .slide')).filter(s => s.style.display !== 'none'); }
function heroGoTo(i) {
  const slides = heroSlides();
  if (!slides.length) return;
  heroIndex = ((i % slides.length) + slides.length) % slides.length;
  slides.forEach((s, k) => s.classList.toggle('active', k === heroIndex));
  document.querySelectorAll('#heroDots button').forEach((d, k) => d.classList.toggle('active', k === heroIndex));
}
function heroNext() { heroGoTo(heroIndex + 1); }
function heroPrev() { heroGoTo(heroIndex - 1); }
function startHeroCarousel() {
  stopHeroCarousel();
  if (!bannerConfig().autoplay) return;
  heroTimer = setInterval(heroNext, bannerConfig().intervalMs);
}
function stopHeroCarousel() {
  if (heroTimer) { clearInterval(heroTimer); heroTimer = null; }
}
function initHeroCarousel() {
  const carousel = document.getElementById('heroCarousel');
  if (!carousel) return;
  const cfg = bannerConfig();
  const slidesBox = carousel.querySelector('.slides');
  // Build the slides from the configured banner list, in list order.
  // The five static banner1..5.jpg divs in index.html are only the
  // first-paint fallback; the saved list wins.
  slidesBox.innerHTML = cfg.items.map(it =>
    `<div class="slide" style="background-image:url(${esc(it.image)})"${it.link ? ` data-link="${esc(it.link)}"` : ''}${it.title ? ` title="${esc(it.title)}" aria-label="${esc(it.title)}"` : ''}></div>`).join('');
  const all = Array.from(carousel.querySelectorAll('.slide'));
  all.forEach(s => s.classList.remove('active'));
  const visible = heroSlides();
  const dots = document.getElementById('heroDots');
  const prev = document.getElementById('heroPrev');
  const next = document.getElementById('heroNext');
  const single = visible.length <= 1;
  if (prev) prev.style.display = single ? 'none' : '';
  if (next) next.style.display = single ? 'none' : '';
  if (dots) dots.style.display = single ? 'none' : '';
  if (!carousel.dataset.bound) {
    carousel.dataset.bound = '1';
    carousel.querySelector('.slides').addEventListener('click', (e) => {
      const slide = e.target.closest('.slide');
      const link = slide && slide.dataset.link;
      if (link) window.open(link, '_blank', 'noopener');
    });
    dots.addEventListener('click', (e) => {
      const b = e.target.closest('button');
      if (!b) return;
      heroGoTo(Number(b.dataset.i));
      startHeroCarousel();
    });
    prev.addEventListener('click', () => { heroPrev(); startHeroCarousel(); });
    next.addEventListener('click', () => { heroNext(); startHeroCarousel(); });
    carousel.addEventListener('mouseenter', stopHeroCarousel);
    carousel.addEventListener('mouseleave', startHeroCarousel);
    carousel.addEventListener('touchstart', (e) => { heroTouchX = e.touches[0].clientX; stopHeroCarousel(); }, { passive: true });
    carousel.addEventListener('touchend', (e) => {
      if (heroTouchX == null) return;
      const dx = e.changedTouches[0].clientX - heroTouchX;
      if (Math.abs(dx) > 40) { if (dx < 0) heroNext(); else heroPrev(); }
      heroTouchX = null;
      startHeroCarousel();
    }, { passive: true });
  }
  dots.innerHTML = visible.map((_, k) => `<button type="button" data-i="${k}" aria-label="Slide ${k + 1}"></button>`).join('');
  heroIndex = 0;
  heroGoTo(0);
  startHeroCarousel();
}

async function route(rerender) {
  await loadConfig();
  applySiteBrand();
  if (!state.user && token()) await loadMe();
  document.documentElement.lang = LANG;
  document.documentElement.dir = LANG === 'fa' ? 'rtl' : 'ltr';
  renderNav(); renderLangMenu(); renderThemeMenu(); renderCurrencySel(); renderAuthLinks(); renderFooter();
  initSearchBox();
  const { seg, query } = parseRoute();
  const view = document.getElementById('view');
  const page = seg[0] || '';
  updateHero(page === '');
  try {
    if (page === '') { await renderHome(view); }
    else if (page === 'products') { await renderProducts(view, query); }
    else if (page === 'datacenters') { await renderDcMapPage(view); }
    else if (page === 'events') { await renderEventsPage(view); }
    else if (page === 'topic' && seg[1]) { await renderTopic(view, seg[1], query); }
    else if (page === 'about') { await renderInfoPage(view, 'about'); }
    else if (page === 'contact') { await renderInfoPage(view, 'contact'); }
    else if (page === 'cooperation') { await renderInfoPage(view, 'cooperation'); }
    else if (page === 'messages') { renderMessagePage(view); }
    else if (page === 'copyright') { await renderInfoPage(view, 'copyright'); }
    else if (page === 'privacy') { await renderInfoPage(view, 'privacy'); }
    else if (page === 'changelog') { await renderInfoPage(view, 'changelog'); }
    else if (page === 'product' && seg[1]) { await renderProductDetail(view, Number(seg[1])); }
    else if (page === 'providers') { await renderProviders(view); }
    else if (page === 'provider' && seg[1]) { await renderProviderDetail(view, seg[1]); }
    else if (page === 'compare') { await renderComparePage(view); }
    else if (page === 'login') { await renderAuthPage(view, 'login'); }
    else if (page === 'register') { await renderAuthPage(view, 'register'); }
    else if (page === 'account') { await renderAccount(view, query); }
    else if (page === 'admin') { await renderAdmin(view, query.get('tab') || 'dashboard', query); }
    else { view.innerHTML = `<h2>${esc(t('notFound'))}</h2><p><a href="/">${esc(t('backHome'))}</a></p>`; }
  } catch (e) {
    console.error(e);
    view.innerHTML = `<div class="error">${esc(e.code || e.message || 'error')}</div>`;
  }
  renderCompareTray();
  window.scrollTo(0, 0);
}
window.addEventListener('popstate', () => route());
window.addEventListener('hashchange', () => { if (redirectLegacyHash()) route(); });
// Intercept same-origin clean-path links so navigation stays in the SPA.
document.addEventListener('click', (e) => {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  const a = e.target.closest && e.target.closest('a[href^="/"]');
  if (!a || a.target === '_blank' || a.hasAttribute('download')) return;
  const url = new URL(a.getAttribute('href'), location.origin);
  if (url.origin !== location.origin) return;
  e.preventDefault();
  navigate(url.pathname + url.search);
});

// ---------------- search box ----------------
let suggestTimer = null;
function initSearchBox() {
  const input = document.getElementById('searchInput');
  const box = document.getElementById('suggestBox');
  if (!input || input.dataset.bound) return;
  input.dataset.bound = '1';
  input.placeholder = t('searchPh');
  const showQuickTags = () => {
    box.innerHTML = `<div class="suggest-quick"><div class="suggest-quick-title">快捷筛选</div><div class="quick-chips">${QUICK_FILTERS.map(([k, label]) => `<a class="quick-chip" href="/products?quick=${k}">${esc(label)}</a>`).join('')}</div></div>`;
    box.style.display = 'block';
    box.querySelectorAll('.quick-chip').forEach(chip => {
      chip.onclick = () => { box.style.display = 'none'; };
    });
  };
  input.addEventListener('focus', () => { if (!input.value.trim()) showQuickTags(); });
  input.addEventListener('click', () => { if (!input.value.trim()) showQuickTags(); });
  input.addEventListener('input', () => {
    clearTimeout(suggestTimer);
    const q = input.value.trim();
    if (!q) { showQuickTags(); return; }
    suggestTimer = setTimeout(async () => {
      try {
        const d = await api('/api/search/suggest?q=' + encodeURIComponent(q));
        if (!d.suggestions.length) { box.style.display = 'none'; return; }
        box.innerHTML = d.suggestions.map(s =>
          `<button type="button" data-type="${s.type}" data-id="${esc(String(s.id))}"><span class="stype">${esc(s.type)}</span>${esc(s.label)}</button>`).join('');
        box.style.display = 'block';
        box.querySelectorAll('button').forEach(b => {
          b.onclick = () => {
            box.style.display = 'none';
            const type = b.dataset.type, id = b.dataset.id;
            if (type === 'product') navigate('/product/' + id);
            else if (type === 'provider') navigate('/provider/' + id);
            else if (type === 'location') navigate('/products?locations=' + encodeURIComponent(id));
            else if (type === 'tag') navigate('/products?tags=' + encodeURIComponent(id));
          };
        });
      } catch { box.style.display = 'none'; }
    }, 200);
  });
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      box.style.display = 'none';
      navigate('/products?q=' + encodeURIComponent(input.value.trim()));
    }
    if (e.key === 'Escape') box.style.display = 'none';
  });
  document.addEventListener('click', (e) => {
    if (!e.target.closest('.search-wrap')) box.style.display = 'none';
  });
}

// ---------------- shared product rendering ----------------
function stockBadge(p) {
  // Archive-sourced plans always carry their capture date, so a
  // snapshot-time price is never mistaken for a current one.
  const arch = (p.source === 'archive' && p.snapshot_date)
    ? ` <span class="badge archive">${esc(t('archiveSnapshot').replace('{d}', p.snapshot_date))}</span>` : '';
  if (p.delisted) return `<span class="badge delisted">${esc(t('delisted'))}</span>${arch}`;
  if (p.stock === 'in') return `<span class="badge in"><span class="stock-dot" aria-hidden="true"></span>${esc(t('inStock'))}</span>${arch}`;
  if (p.stock === 'out') return `<span class="badge out">${esc(t('outOfStock'))}</span>${arch}`;
  if (p.stock === 'need_login' || p.stock === 'need_verify') return `<span class="badge need-login">${esc(t(p.stock === 'need_verify' ? 'needVerifyStock' : 'needLoginStock'))}</span>${arch}`;
  return `<span class="badge unknown">${esc(t('unknownStock'))}</span>${arch}`;
}
function providerLogoHtml(p, size) {
  if (p.provider_logo) {
    return `<img class="provider-logo" src="${esc(p.provider_logo)}" alt="${esc(p.provider_name)}" onerror="this.outerHTML='<span class=\\'provider-logo-fallback\\'>${esc((p.provider_name || '?')[0])}</span>'">`;
  }
  return `<span class="provider-logo-fallback">${esc((p.provider_name || '?')[0])}</span>`;
}
function buyButtonHtml(p, small) {
  const cls = small ? 'btn small' : 'btn';
  // Delisted or out of stock: greyed out and unclickable.
  if (p.delisted) return `<button class="${cls} out" disabled>${esc(t('delisted'))}</button>`;
  // Out of stock: greyed out and unclickable (existing behaviour, kept);
  // the button reads "缺货" (buyOutOfStock) rather than the badge text.
  if (p.stock === 'out') return `<button class="${cls} out" disabled>${esc(t('buyOutOfStock'))}</button>`;
  if (p.stock === 'need_login' || p.stock === 'need_verify') return `<button class="${cls} out" disabled>${esc(t(p.stock === 'need_verify' ? 'needVerifyStock' : 'needLoginStock'))}</button>`;
  return `<button class="${cls} buy" data-buy="${p.id}">${esc(t('buy'))}</button>`;
}
function subscribeButtonHtml(p, small) {
  const cls = small ? 'btn small sub' : 'btn sub';
  // Short label in all states: the card buttons must fit three abreast.
  // Logged-out users still land on the login page when they click
  // (bindProductButtons), i.e. the same flow as the old long label.
  const label = state.user && p.subscribed ? t('subscribed') : t('subscribe');
  return `<button class="${cls} ${p.subscribed ? 'active' : ''}" data-sub="${p.id}">${esc(label)}</button>`;
}
function specRowsHtml(p, all) {
  // Fixed card order (admin toggles visibility only, never order):
  // CPU/内存, 硬盘/流量, IPv4/IPv6, 端口/容器类型, then the optional
  // CPU 型号/架构 rows when enabled in Card Display.
  const rows = [
    ['cpu', 'cpu', t('cpuLbl'), p.cpu ? `${p.cpu} vCPU` : '—'],
    ['ram', 'ram', t('ramLbl'), fmtRam(p.ram_mb)],
    ['storage', 'storage', t('storageLbl'), fmtGB(p.storage_gb) + (p.disk_type ? ` ${esc(p.disk_type)}` : '')],
    ['traffic', 'traffic', t('trafficLbl'), p.traffic_unlimited ? t('unlimited') : fmtGB(p.traffic_gb)],
    ['ip', 'ip', t('ipv4Lbl'), p.ipv4 != null ? String(p.ipv4) : '—'],
    ['ip', 'ip', t('ipv6Lbl'), p.ipv6 != null ? String(p.ipv6) : '—'],
    ['port_speed', 'gauge', t('portLbl'), p.port_speed ? esc(p.port_speed) : '—'],
    ['virtualization', 'virt', t('containerTypeLbl'), p.virtualization ? esc(p.virtualization) : '—'],
    ['cpu_model', 'tag', t('cpuModelLbl'), p.cpu_model ? esc(p.cpu_model) : '—'],
    ['arch', 'cpu', t('archLbl'), p.arch ? esc(p.arch) : '—'],
  ];
  const visible = all ? rows : rows.slice(0, 6); // card: 6 items, no port/container; popover: all
  return visible.map(([, ic, k, v]) => `<div><span class="spec-ic">${ICONS[ic] || ''}${k}</span><b>${v}</b></div>`).join('');
}
// Custom tags (9929, 解锁, ...) render as chips directly under the
// location line. System (nav) tags only classify the product into a
// nav page and are not shown on the card. Tag types come from
// /api/config tagLibrary; unknown tags count as custom.

// Stored timestamps are SQLite UTC ("2026-12-26 04:11:31"); display
// them in the project timezone from /api/config.
function fmtProjectTime(v) {
  if (!v) return '—';
  const iso = String(v).replace(' ', 'T') + (String(v).endsWith('Z') ? '' : 'Z');
  const d = new Date(iso);
  if (isNaN(d)) return String(v).replace('T', ' ').slice(0, 19);
  const tz = (state.config && state.config.timezone) || 'Asia/Shanghai';
  try {
    return new Intl.DateTimeFormat('sv-SE', { timeZone: tz, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }).format(d);
  } catch { return d.toISOString().replace('T', ' ').slice(0, 19); }
}
function customTagsHtml(p) {
  const lib = (state.config && state.config.tagLibrary) || [];
  const system = new Set(lib.filter(e => e && e.type === 'nav').map(e => e.name));
  const custom = (p.tags || []).filter(tg => !system.has(tg));
  if (!custom.length) return '';
  return `<div class="tags" style="margin-top:4px">${custom.map(tg => `<span class="tag">${esc(tg)}</span>`).join('')}</div>`;
}

// ---------------- quick filters / stock events ----------------
// /api/products accepts quick=in|cn2|9929|cheap; /api/home may carry
// events[]. Everything here tolerates missing fields.
// Custom tags (CN2, 9929, ...) stay off nav/topic pages: only the
// stock and price quick filters are shown there.
const QUICK_FILTERS = [
  ['in', '现货'], ['cheap', '白菜价'],
];
function quickChipsHtml(active) {
  return `<div class="quick-chips" role="group" aria-label="快捷筛选">${QUICK_FILTERS.map(([k, label]) =>
    `<a class="quick-chip${active === k ? ' active' : ''}" href="/products?quick=${k}">${esc(label)}</a>`).join('')}</div>`;
}
// Relative time for events; absolute time stays in the title attr.
function relTime(v) {
  if (!v) return '';
  const iso = String(v).replace(' ', 'T') + (/Z$|[+-]\d\d:?\d\d$/.test(String(v)) ? '' : 'Z');
  const d = new Date(iso);
  if (isNaN(d)) return String(v).replace('T', ' ').slice(5, 16);
  const diff = Math.max(0, (Date.now() - d.getTime()) / 1000);
  if (diff < 60) return '刚刚';
  if (diff < 3600) return Math.floor(diff / 60) + ' 分钟前';
  if (diff < 86400) return Math.floor(diff / 3600) + ' 小时前';
  if (diff < 86400 * 7) return Math.floor(diff / 86400) + ' 天前';
  return fmtProjectTime(v).slice(0, 16);
}
const EVENT_META = {
  restock: ['补货', 'ev-restock'], soldout: ['售罄', 'ev-soldout'],
  location: ['机房变动', 'ev-location'], qty: ['库存变化', 'ev-qty'], new: ['上新', 'ev-new'],
  let_offer: ['新优惠', 'ev-let'],
};
function eventChangeText(e) {
  if (e.detail) return String(e.detail);
  const bits = [];
  const stockLabel = v => ({ in: '有货', out: '缺货', unknown: '未知', need_login: '需登录', need_verify: '需验证' }[v] || v || '—');
  if (e.prev_stock != null || e.new_stock != null) bits.push(`库存 ${stockLabel(e.prev_stock)} → ${stockLabel(e.new_stock)}`);
  if (e.prev_qty != null || e.new_qty != null) bits.push(`数量 ${e.prev_qty ?? '—'} → ${e.new_qty ?? '—'}`);
  if (Array.isArray(e.locations) && e.locations.length) bits.push('机房 ' + e.locations.join('、'));
  return bits.join(' · ');
}
function stockEventsHtml(events, opts = {}) {
  const limit = opts.limit || 5;
  const list = (Array.isArray(events) ? events : []).slice(0, limit);
  const items = list.length ? `<ol class="event-timeline">${list.map(e => {
    const [label, cls] = EVENT_META[e.event_type] || [e.event_type || '动态', 'ev-qty'];
    const name = e.product_id
      ? `<a href="/product/${esc(String(e.product_id))}">${esc(e.product_name || '')}</a>`
      : esc(e.product_name || '');
    const change = eventChangeText(e);
    const buy = e.buy_url && /^https?:\/\//i.test(e.buy_url)
      ? `<a class="event-buy" href="${esc(e.buy_url)}" target="_blank" rel="noopener">购买 →</a>` : '';
    const srcLabel = e.source || (e.event_type === 'let_offer' ? 'LowEndTalk' : '补货监控');
    const src = e.source_url && /^https?:\/\//i.test(e.source_url)
      ? `<a class="event-source" href="${esc(e.source_url)}" target="_blank" rel="noopener">来源：${esc(srcLabel)} 原帖 →</a>`
      : `<span class="event-source">来源：${esc(srcLabel)}</span>`;
    return `<li class="event-item ${cls}">
      <span class="event-dot" aria-hidden="true"></span>
      <span class="event-tag ${cls}">${esc(label)}</span>
      <span class="event-main"><b>${esc(e.provider_name || '')}</b> ${name}${change ? `<span class="event-change">${esc(change)}</span>` : ''} ${src}</span>
      ${buy}
      <time class="event-time" title="${esc(fmtProjectTime(e.created_at))}">${esc(relTime(e.created_at))}</time>
    </li>`;
  }).join('')}</ol>`
    : `<div class="notice event-empty">暂无实时优惠，商家补货、上新或新优惠推送出现后会在这里第一时间显示。</div>`;
  const more = opts.more === false ? '' : `<a href="/events">${esc(t('viewAll'))} →</a>`;
  return `<div class="section section-head"><h2>实时优惠</h2>${more}</div>
    <div class="panel event-panel">${items}</div>`;
}
// All stock events page (/events): newest 100, same timeline.
async function renderEventsPage(view) {
  const d = await api('/api/stock-events?limit=100').catch(() => ({ items: [] }));
  view.innerHTML = stockEventsHtml(d.items || [], { limit: 100, more: false });
}
function statCardHtml(value, label) {
  return `<div class="stat"><span class="stat-body"><b>${value ?? 0}</b><span>${esc(label)}</span></span></div>`;
}

function cardHtml(p, opts = {}) {
  const inCompare = state.compare.has(p.id);
  return `<article class="card" tabindex="0">
    <div class="card-row1">
      <span class="provider-tag" role="button" tabindex="0" data-provider-tag="${p.provider_id}" title="${esc(p.provider_name)}">${providerLogoHtml(p)}
      <span class="provider-name">${esc(p.provider_name)}</span></span>
      <span class="card-row1-right">${p.featured ? `<span class="tag tag-featured">推荐</span>` : ''}${stockBadge(p)}</span>
    </div>
    <h3 class="card-name"><a href="/product/${p.id}" title="${esc(p.name)}">${esc(p.name)}</a></h3>
    <div class="specs">${specRowsHtml(p)}</div>
    ${locLineHtml(p)}
    <div class="card-tags">${customTagsHtml(p)}${p.promo_code ? `<div class="tags"><span class="tag">优惠码 ${esc(p.promo_code)}</span></div>` : ''}</div>
    <div class="card-footer">
      <div class="price card-price">${priceHtml(p)}</div>
      <div class="card-actions">${buyButtonHtml(p, true)}${subscribeButtonHtml(p, true)}${tgButtonHtml(p, true)}</div>
    </div>
    ${opts.compare ? `<label class="compare-check"><input type="checkbox" data-compare="${p.id}" ${inCompare ? 'checked' : ''}> ${esc(t('compareAdd'))}</label>` : ''}
    <div class="popover" aria-hidden="true">
      <div class="pop-provider" data-provider-id="${p.provider_id}">
        <div class="pop-provider-head">${p.provider_slug ? `<a href="/provider/${esc(p.provider_slug)}">${esc(p.provider_name)}</a>` : esc(p.provider_name || '')}${p.provider_premium ? ` 推荐` : ''}</div>
        <div class="pop-provider-body"></div>
      </div>
      <h4>${esc(t('details'))} — ${esc(p.name)}</h4>
      <div class="specs">${specRowsHtml(p, true)}</div>
      <div class="locs locs-all">${esc(t('locations'))}: ${esc(locAll(p.locations))}</div>
      ${customTagsHtml(p)}
      <div class="locs">${esc(t('priceLbl'))}: ${priceText(p)} · ${esc(t('stock'))}: ${stockBadge(p)}</div>
      <div class="locs">${esc(t('testIp'))}: ${esc(p.test_ip || '—')}</div>
      <div class="locs">${esc(t('updatedAt'))}: ${esc(fmtProjectTime(p.updated_at))}</div>
    </div>
  </article>`;
}
function tableHtml(items) {
  const rows = items.map(p => `<tr data-provider-id="${p.provider_id}" data-provider-name="${esc(p.provider_name || '')}" data-provider-slug="${esc(p.provider_slug || '')}">
    <td><a href="/product/${p.id}"><b>${esc(p.name)}</b></a> <br><span class="muted">${esc(p.provider_name)}</span></td>
    <td>${p.cpu != null ? p.cpu : '—'}</td>
    <td>${fmtRam(p.ram_mb)}</td>
    <td>${fmtGB(p.storage_gb)}</td>
    <td>${p.traffic_unlimited ? t('unlimited') : fmtGB(p.traffic_gb)}</td>
    <td><span class="locs-wrap locs-td" tabindex="0" data-loc-tip="${esc(t('locations'))}: ${esc(locAll(p.locations))}"><span class="locs-one">${esc(locSummary(p.locations))}</span></span></td>
    <td><b>${priceText(p)}</b></td>
    <td>${stockBadge(p)}</td>
    <td style="white-space:nowrap">${buyButtonHtml(p, true)} ${subscribeButtonHtml(p, true)} ${tgButtonHtml(p, true)}</td>
  </tr>`).join('');
  return `<div class="table-scroll"><table class="list"><thead><tr>
    <th>${esc(t('products'))}</th><th>${esc(t('cpu'))}</th><th>${esc(t('ram'))}</th><th>${esc(t('storage'))}</th>
    <th>${esc(t('traffic'))}</th><th>${esc(t('location'))}</th><th>${esc(t('price'))}</th><th>${esc(t('stock'))}</th>
    <th>${esc(t('actions'))}</th>
  </tr></thead><tbody>${rows}</tbody></table></div>`;
}
function openGuestSubscribe(id, btn) {
  const saved = JSON.parse(localStorage.getItem('guest_contact') || '{}');
  const overlay = document.createElement('div');
  overlay.style.cssText = 'position:fixed;inset:0;background:rgba(0,0,0,.45);display:flex;align-items:center;justify-content:center;z-index:1000';
  overlay.innerHTML = `<div style="background:var(--surface);border-radius:14px;padding:22px;width:min(92vw,360px)">
    <h3 style="margin:0 0 6px">订阅补货通知</h3>
    <p class="muted" style="margin:0 0 14px">不用注册，填邮箱或 TG 用户名即可（二选一）。</p>
    <label style="display:block;margin-bottom:10px">邮箱<input id="gsEmail" type="email" value="${esc(saved.email || '')}" placeholder="you@example.com" style="width:100%;padding:10px;border:1px solid var(--border);border-radius:10px;margin-top:4px"></label>
    <label style="display:block;margin-bottom:16px">TG 用户名<input id="gsTg" value="${esc(saved.telegram || '')}" placeholder="@username" style="width:100%;padding:10px;border:1px solid var(--border);border-radius:10px;margin-top:4px"></label>
    <div style="display:flex;gap:10px;justify-content:flex-end">
      <button class="btn" id="gsCancel" type="button">取消</button>
      <button class="btn primary" id="gsOk" type="button">订阅</button>
    </div>
  </div>`;
  document.body.appendChild(overlay);
  overlay.onclick = (e) => { if (e.target === overlay) overlay.remove(); };
  overlay.querySelector('#gsCancel').onclick = () => overlay.remove();
  overlay.querySelector('#gsOk').onclick = async () => {
    const email = overlay.querySelector('#gsEmail').value.trim();
    const telegram = overlay.querySelector('#gsTg').value.trim();
    if (!email && !telegram) { alert('邮箱或 TG 用户名至少填一个'); return; }
    try {
      await api('/api/guest-subscriptions', { method: 'POST', body: JSON.stringify({ product_id: id, email, telegram }) });
      localStorage.setItem('guest_contact', JSON.stringify({ email, telegram }));
      overlay.remove();
      if (btn) { btn.classList.add('active'); btn.textContent = t('subscribed'); }
      alert('订阅成功，补货时通知你');
    } catch (err) { alert(err.code || err.message); }
  };
}
function bindProductButtons(root) {
  root.querySelectorAll('[data-buy]').forEach(b => {
    b.onclick = async (e) => {
      e.stopPropagation();
      const id = Number(b.dataset.buy);
      try {
        const d = await api('/api/products/' + id + '/click', { method: 'POST' });
        if (d.url) window.open(d.url, '_blank', 'noopener');
      } catch { /* ignore */ }
    };
  });
  root.querySelectorAll('[data-sub]').forEach(b => {
    b.onclick = async (e) => {
      e.stopPropagation();
      const id = Number(b.dataset.sub);
      if (!state.user) { openGuestSubscribe(id, b); return; }
      try {
        if (b.classList.contains('active')) {
          await api('/api/subscriptions/' + id, { method: 'DELETE' });
          b.classList.remove('active'); b.textContent = t('subscribe');
        } else {
          await api('/api/subscriptions', { method: 'POST', body: JSON.stringify({ product_id: id }) });
          b.classList.add('active'); b.textContent = t('subscribed');
        }
      } catch (err) {
        if (err.code === 'needs_contact') { alert(t('needsContact')); navigate('/account'); }
        else alert(err.code || err.message);
      }
    };
  });
  root.querySelectorAll('[data-compare]').forEach(c => {
    c.onchange = () => {
      const id = Number(c.dataset.compare);
      if (c.checked) {
        if (state.compare.size >= 4) { c.checked = false; alert(t('compareEmpty')); return; }
        state.compare.add(id);
      } else state.compare.delete(id);
      localStorage.setItem('sim_compare', JSON.stringify([...state.compare]));
      renderCompareTray();
    };
  });
}

// ---------------- provider hover popovers ----------------
// Cards and list rows show a floating provider-info layer on hover:
// provider name, description, website link, in-stock product count and a
// Telegram entry when the provider has one. Data comes from the existing
// /api/providers list (loaded once, cached); no new backend endpoint.
// The layer appears after a short delay and hides on mouse leave; it sits
// below the card/row so it never covers the action buttons. Mobile has no
// hover, so nothing special happens there; the provider name links to the
// provider page.
const PROVIDER_HOVER_DELAY_MS = 350;
let providerCache = null, providerCachePromise = null;
let hoverTimer = null, hoverTarget = null, suppressNameClick = false;
function loadProviders() {
  if (providerCache) return Promise.resolve(providerCache);
  if (!providerCachePromise) {
    providerCachePromise = api('/api/providers').then(d => {
      providerCache = new Map((d.items || []).map(pr => [pr.id, pr]));
      return providerCache;
    }).catch(() => {
      providerCachePromise = null;
      return new Map();
    });
  }
  return providerCachePromise;
}
// Meta rows under the provider name: description, website link, in-stock
// count, Telegram entry. Rows with no data are omitted, never blank.
function providerInfoBodyHtml(pr) {
  let h = '';
  if (pr.description) h += `<p class="muted pop-provider-desc">${esc(pr.description)}</p>`;
  h += `<div class="pop-provider-meta">`;
  if (pr.website) h += `<a href="${esc(pr.website)}" target="_blank" rel="noopener">${esc(t('website'))} ↗</a>`;
  if (pr.in_stock_count != null) h += `<span>${esc(t('inStock'))}: ${pr.in_stock_count}</span>`;
  const tg = tgUrl(pr.telegram);
  if (tg) h += `<a class="btn small tg" href="${esc(tg)}" target="_blank" rel="noopener"><span class="spec-ic">${ICONS.tg}</span>Telegram</a>`;
  h += `</div>`;
  return h;
}
function providerHeadHtml(name, slug) {
  return slug ? `<a href="/provider/${esc(slug)}">${esc(name)}</a>` : esc(name || '');
}
async function fillProviderSection(section) {
  if (!section || section.dataset.filled) return;
  const map = await loadProviders();
  const pr = map.get(Number(section.dataset.providerId));
  if (!pr) return;
  const body = section.querySelector('.pop-provider-body');
  if (!body) return;
  body.innerHTML = providerInfoBodyHtml(pr);
  section.dataset.filled = '1';
}
function hideHoverPopovers() {
  document.querySelectorAll('.card.popover-open').forEach(c => c.classList.remove('popover-open'));
  const pop = document.getElementById('providerPop');
  if (pop) pop.hidden = true;
}
function positionProviderPop(pop, row) {
  const r = row.getBoundingClientRect();
  const w = Math.min(380, window.innerWidth - 32);
  pop.style.width = w + 'px';
  pop.style.left = Math.max(16, Math.min(r.left, window.innerWidth - w - 16)) + 'px';
  pop.style.top = (r.bottom + 6) + 'px';
  // Flip above the row when there is no room below.
  const h = pop.offsetHeight;
  if (r.bottom + 6 + h > window.innerHeight && r.top - 6 - h > 0) {
    pop.style.top = (r.top - 6 - h) + 'px';
  }
}
async function showHoverPopover(t) {
  if (t.kind === 'card') {
    const section = t.el.querySelector('.pop-provider');
    if (section) await fillProviderSection(section);
    if (!hoverTarget || hoverTarget.el !== t.el) return; // moved on meanwhile
    t.el.classList.add('popover-open');
    return;
  }
  const pop = document.getElementById('providerPop');
  if (!pop) return;
  const id = Number(t.el.dataset.providerId);
  pop.innerHTML = `<div class="pop-provider-head">${providerHeadHtml(t.el.dataset.providerName, t.el.dataset.providerSlug)}</div><div class="pop-provider-body"></div>`;
  positionProviderPop(pop, t.el);
  pop.hidden = false;
  const map = await loadProviders();
  if (!hoverTarget || hoverTarget.el !== t.el) return; // moved on meanwhile
  const pr = map.get(id);
  const body = pop.querySelector('.pop-provider-body');
  if (body && pr) body.innerHTML = providerInfoBodyHtml(pr);
  positionProviderPop(pop, t.el);
}
function clearHoverTimer() {
  if (hoverTimer) { clearTimeout(hoverTimer); hoverTimer = null; }
}
function hoverTargetOf(node) {
  if (!node || node === document) return null;
  const name = node.closest ? node.closest('.card-name') : null;
  if (name) return { kind: 'card', el: name.closest('.card') };
  const tr = node.closest ? node.closest('tr[data-provider-id]') : null;
  if (tr) return { kind: 'row', el: tr };
  return null;
}
function bindProviderPopovers() {
  // Warm the cache on first entry so the data is usually ready when the
  // delay elapses; the timer still gates the actual display.
  document.addEventListener('mouseover', (e) => {
    const t = hoverTargetOf(e.target);
    if (!t) return;
    if (hoverTarget && hoverTarget.el === t.el) return; // moving within target
    clearHoverTimer();
    hideHoverPopovers();
    hoverTarget = t;
    loadProviders();
    hoverTimer = setTimeout(() => { showHoverPopover(t); }, PROVIDER_HOVER_DELAY_MS);
  });
  document.addEventListener('mouseout', (e) => {
    if (!hoverTarget) return;
    if (hoverTarget.el.contains(e.relatedTarget)) return; // still inside target
    const pop = document.getElementById('providerPop');
    if (pop && pop.contains(e.relatedTarget)) return; // moved into the popover
    clearHoverTimer();
    hoverTarget = null;
    hideHoverPopovers();
  });
  const pop = document.getElementById('providerPop');
  if (pop) {
    // Leaving the shared row popover hides it (unless back onto its row).
    pop.addEventListener('mouseout', (e) => {
      if (hoverTarget && hoverTarget.el.contains(e.relatedTarget)) return;
      hoverTarget = null;
      hideHoverPopovers();
    });
  }
  // Clicking a card's merchant tag (logo + name) toggles its detail
  // popover open — this is the touch path (no hover on mobile) and the
  // desktop path alike. A click anywhere else closes open popovers,
  // except clicks inside an open popover itself (its links/buttons).
  const toggleCardPopover = (card) => {
    if (!card) return;
    clearHoverTimer();
    if (card.classList.contains('popover-open')) {
      card.classList.remove('popover-open');
      if (hoverTarget && hoverTarget.el === card) hoverTarget = null;
      return;
    }
    hideHoverPopovers();
    const section = card.querySelector('.pop-provider');
    if (section) fillProviderSection(section);
    hoverTarget = { kind: 'card', el: card };
    card.classList.add('popover-open');
  };
  document.addEventListener('click', (e) => {
    if (suppressNameClick) { suppressNameClick = false; e.preventDefault(); e.stopPropagation(); return; }
    const loc = e.target.closest ? e.target.closest('.locs-wrap') : null;
    if (loc && !e.target.closest('.popover')) {
      const was = loc.classList.contains('tip-open');
      document.querySelectorAll('.locs-wrap.tip-open').forEach(el => el.classList.remove('tip-open'));
      if (!was) loc.classList.add('tip-open');
      return;
    }
    document.querySelectorAll('.locs-wrap.tip-open').forEach(el => el.classList.remove('tip-open'));
    const tag = e.target.closest ? e.target.closest('.provider-tag') : null;
    if (tag) {
      e.preventDefault();
      toggleCardPopover(tag.closest('.card'));
      return;
    }
    if (e.target.closest && e.target.closest('.popover')) return; // inside an open popover
    if (!e.target.closest || !e.target.closest('.card.popover-open')) {
      clearHoverTimer();
      hoverTarget = null;
      hideHoverPopovers();
    }
  });
  // Mobile: long-press the product name opens the same detail popover
  // as desktop hover, without navigating to the detail page.
  let pressTimer = null;
  document.addEventListener('touchstart', (e) => {
    const name = e.target.closest ? e.target.closest('.card-name') : null;
    if (!name) return;
    clearTimeout(pressTimer);
    pressTimer = setTimeout(() => {
      suppressNameClick = true;
      toggleCardPopover(name.closest('.card'));
    }, 500);
  }, { passive: true });
  const cancelPress = () => clearTimeout(pressTimer);
  document.addEventListener('touchend', cancelPress, { passive: true });
  document.addEventListener('touchmove', cancelPress, { passive: true });
  document.addEventListener('touchcancel', cancelPress, { passive: true });
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Enter' && e.key !== ' ') return;
    const tag = e.target.closest ? e.target.closest('.provider-tag') : null;
    if (!tag) return;
    e.preventDefault();
    toggleCardPopover(tag.closest('.card'));
  });
  // Keyboard users get the card popover via :focus-within; fill its
  // provider section too.
  document.addEventListener('focusin', (e) => {
    const card = e.target.closest ? e.target.closest('.card') : null;
    if (!card) return;
    const section = card.querySelector('.pop-provider');
    if (section) fillProviderSection(section);
  });
  window.addEventListener('scroll', () => {
    if (hoverTarget && hoverTarget.kind === 'row') { hoverTarget = null; hideHoverPopovers(); }
  }, true);
  window.addEventListener('resize', hideHoverPopovers);
}
function renderCompareTray() {
  const el = document.getElementById('compareTray');
  if (!el) return;
  if (!state.compare.size) { el.innerHTML = ''; return; }
  el.innerHTML = `<div class="compare-tray">
    <span>${esc(t('compare'))}: ${state.compare.size}/4</span>
    <button class="btn small primary" id="goCompare">${esc(t('compareTitle'))}</button>
    <button class="btn small" id="clearCompare">${esc(t('clearCompare'))}</button>
  </div>`;
  document.getElementById('goCompare').onclick = () => { navigate('/compare'); };
  document.getElementById('clearCompare').onclick = () => {
    state.compare.clear();
    localStorage.setItem('sim_compare', '[]');
    renderCompareTray(); route(true);
  };
}

// ---------------- datacenter map ----------------
// City coordinates [lat, lon] for every LOC_CITY entry; unknown
// cities are skipped on the map (still listed in filters/cards).
const LOC_COORDS = {
  'Los Angeles':[34.05,-118.24],'New York':[40.71,-74.01],'San Jose':[37.34,-121.89],
  'Seattle':[47.61,-122.33],'Chicago':[41.88,-87.63],'Dallas':[32.78,-96.8],
  'Miami':[25.76,-80.19],'Portland':[45.52,-122.68],'Salt Lake':[40.76,-111.89],
  'Tampa':[27.95,-82.46],'Detroit':[42.33,-83.05],'Ashburn':[39.04,-77.49],
  'Atlanta':[33.75,-84.39],'Buffalo':[42.89,-78.88],'Phoenix':[33.45,-112.07],'Hong Kong':[22.32,114.17],
  'Tokyo':[35.68,139.69],'Osaka':[34.69,135.5],'Singapore':[1.35,103.82],
  'Sydney':[-33.87,151.21],'Melbourne':[-37.81,144.96],'Seoul':[37.57,126.98],
  'Taipei':[25.03,121.57],'Mumbai':[19.08,72.88],'London':[51.51,-0.13],
  'Worcestershire':[52.19,-2.22],'Frankfurt':[50.11,8.68],'Dusseldorf':[51.23,6.77],
  'Falkenstein':[50.48,12.37],'Amsterdam':[52.37,4.9],'Paris':[48.86,2.35],
  'Roubaix':[50.69,3.17],'Sofia':[42.7,23.32],'Moscow':[55.76,37.62],
  'Toronto':[43.65,-79.38],'Montreal':[45.5,-73.57],'Vancouver':[49.28,-123.12],
  'Auckland':[-36.85,174.76],'Johannesburg':[-26.2,28.05],'Aydin':[37.84,27.85],
  'Istanbul':[41.01,28.98],'Karachi':[24.86,67.0],'Dublin':[53.35,-6.26],
  'Beauharnois':[45.31,-73.87],'Helsinki':[60.17,24.94],'Stockholm':[59.33,18.07],
  'Zurich':[47.38,8.54],'Vienna':[48.21,16.37],
  'Denver':[39.74,-104.99],
  'Las Vegas':[36.17,-115.14],
  'Houston':[29.76,-95.37],
  'San Francisco':[37.77,-122.42],
  'San Diego':[32.72,-117.16],
  'Sacramento':[38.58,-121.49],
  'Fremont':[37.55,-121.99],
  'Boston':[42.36,-71.06],
  'Washington':[38.91,-77.04],
  'Philadelphia':[39.95,-75.17],
  'Pittsburgh':[40.44,-79.99],
  'Charlotte':[35.23,-80.84],
  'Raleigh':[35.78,-78.64],
  'Nashville':[36.16,-86.78],
  'Memphis':[35.15,-90.05],
  'Kansas City':[39.1,-94.58],
  'St Louis':[38.63,-90.2],
  'Minneapolis':[44.98,-93.27],
  'Milwaukee':[43.04,-87.91],
  'Cleveland':[41.5,-81.69],
  'Columbus':[39.96,-83.0],
  'Cincinnati':[39.1,-84.51],
  'Indianapolis':[39.77,-86.16],
  'Tucson':[32.22,-110.97],
  'Albuquerque':[35.08,-106.65],
  'Salt Lake City':[40.76,-111.89],
  'Boise':[43.62,-116.21],
  'Reno':[39.53,-119.81],
  'Honolulu':[21.31,-157.86],
  'Anchorage':[61.22,-149.9],
  'Jacksonville':[30.33,-81.66],
  'Orlando':[28.54,-81.38],
  'New Orleans':[29.95,-90.07],
  'Oklahoma City':[35.47,-97.52],
  'Austin':[30.27,-97.74],
  'San Antonio':[29.42,-98.49],
  'El Paso':[31.76,-106.49],
  'Bend':[44.06,-121.31],
  'Spokane':[47.66,-117.43],
  'Calgary':[51.04,-114.07],
  'Edmonton':[53.55,-113.49],
  'Ottawa':[45.42,-75.7],
  'Winnipeg':[49.9,-97.14],
  'Quebec City':[46.81,-71.21],
  'Mexico City':[19.43,-99.13],
  'Sao Paulo':[-23.55,-46.63],
  'Santiago':[-33.45,-70.67],
  'Buenos Aires':[-34.6,-58.38],
  'Bogota':[4.71,-74.07],
  'Lima':[-12.05,-77.04],
  'Manchester':[53.48,-2.24],
  'Birmingham':[52.48,-1.9],
  'Edinburgh':[55.95,-3.19],
  'Glasgow':[55.86,-4.25],
  'Cardiff':[51.48,-3.18],
  'Berlin':[52.52,13.4],
  'Munich':[48.14,11.58],
  'Hamburg':[53.55,9.99],
  'Nuremberg':[49.45,11.08],
  'Stuttgart':[48.78,9.18],
  'Cologne':[50.94,6.96],
  'Dortmund':[51.51,7.47],
  'Rotterdam':[51.92,4.48],
  'Brussels':[50.85,4.35],
  'Luxembourg':[49.61,6.13],
  'Marseille':[43.3,5.37],
  'Lyon':[45.76,4.83],
  'Strasbourg':[48.57,7.75],
  'Gravelines':[50.99,2.13],
  'Madrid':[40.42,-3.7],
  'Barcelona':[41.39,2.17],
  'Lisbon':[38.72,-9.14],
  'Milan':[45.46,9.19],
  'Rome':[41.9,12.5],
  'Warsaw':[52.23,21.01],
  'Krakow':[50.06,19.94],
  'Prague':[50.08,14.44],
  'Budapest':[47.5,19.04],
  'Bucharest':[44.43,26.1],
  'Athens':[37.98,23.73],
  'Copenhagen':[55.68,12.57],
  'Oslo':[59.91,10.75],
  'Reykjavik':[64.15,-21.94],
  'Tallinn':[59.44,24.75],
  'Riga':[56.95,24.11],
  'Vilnius':[54.69,25.28],
  'Kyiv':[50.45,30.52],
  'Kiev':[50.45,30.52],
  'Chisinau':[47.01,28.86],
  'Belgrade':[44.82,20.46],
  'Zagreb':[45.81,15.98],
  'Ljubljana':[46.05,14.51],
  'Bratislava':[48.15,17.11],
  'Saint Petersburg':[59.93,30.34],
  'Novosibirsk':[55.01,82.93],
  'Ankara':[39.93,32.86],
  'Izmir':[38.42,27.14],
  'Bursa':[40.19,29.06],
  'Dubai':[25.2,55.27],
  'Doha':[25.29,51.53],
  'Riyadh':[24.71,46.68],
  'Tel Aviv':[32.09,34.78],
  'Cairo':[30.04,31.24],
  'Lagos':[6.52,3.37],
  'Nairobi':[-1.29,36.82],
  'Cape Town':[-33.92,18.42],
  'Delhi':[28.61,77.21],
  'Bangalore':[12.97,77.59],
  'Chennai':[13.08,80.27],
  'Hyderabad':[17.39,78.49],
  'Pune':[18.52,73.86],
  'Kolkata':[22.57,88.36],
  'Lahore':[31.55,74.34],
  'Dhaka':[23.81,90.41],
  'Bangkok':[13.76,100.5],
  'Kuala Lumpur':[3.14,101.69],
  'Jakarta':[-6.21,106.85],
  'Manila':[14.6,120.98],
  'Ho Chi Minh':[10.82,106.63],
  'Hanoi':[21.03,105.85],
  'Shanghai':[31.23,121.47],
  'Beijing':[39.9,116.4],
  'Shenzhen':[22.55,114.06],
  'Guangzhou':[23.13,113.26],
  'Chengdu':[30.57,104.07],
  'Wuhan':[30.59,114.31],
  'Nanjing':[32.06,118.8],
  'Hangzhou':[30.27,120.15],
  'Macau':[22.2,113.55],
  'Taichung':[24.14,120.68],
  'Kaohsiung':[22.62,120.31],
  'Busan':[35.18,129.08],
  'Nagoya':[35.18,136.91],
  'Fukuoka':[33.59,130.4],
  'Perth':[-31.95,115.86],
  'Brisbane':[-27.47,153.03],
  'Adelaide':[-34.93,138.6],
  'Canberra':[-35.28,149.13],
  'Wellington':[-41.29,174.78],
  'Christchurch':[-43.53,172.64],
  'Almaty':[43.24,76.89],
  'Tbilisi':[41.72,44.79],
  'Yerevan':[40.19,44.51],
  'Baku':[40.41,49.87],
  'Tashkent':[41.31,69.24],
  'Colombo':[6.93,79.86],
  'Kathmandu':[27.71,85.32],
  'Ulaanbaatar':[47.89,106.91],
};
// Simplified continent outlines (equirectangular, viewBox 1000x500).
const WORLD_PATHS = [
  'M60,120 L150,70 L260,55 L330,80 L320,130 L285,150 L300,185 L265,210 L235,195 L215,235 L195,270 L175,250 L150,215 L110,200 L75,165 Z', // North America
  'M195,275 L235,260 L275,285 L285,340 L260,420 L235,455 L220,400 L205,330 Z', // South America
  'M455,110 L500,75 L560,70 L600,95 L575,125 L540,120 L530,150 L495,165 L470,145 L450,135 Z', // Europe
  'M460,180 L545,170 L590,210 L575,300 L540,365 L505,330 L480,260 L455,220 Z', // Africa
  'M575,90 L700,55 L850,70 L920,120 L880,165 L820,160 L800,210 L760,250 L720,215 L680,240 L650,195 L600,180 L575,140 Z', // Asia
  'M735,235 L770,225 L790,270 L765,310 L740,275 Z', // SE Asia
  'M800,320 L890,305 L925,350 L885,395 L815,385 L790,350 Z', // Australia
  'M905,415 L945,400 L955,440 L920,455 Z', // New Zealand
];
function mapXY(lat, lon) { return [((lon + 180) / 360 * 1000).toFixed(1), ((90 - lat) / 180 * 500).toFixed(1)]; }
function dcMapHtml(locs) {
  const pts = (locs || []).filter(l => LOC_COORDS[l.city])
    .sort((a, b) => b.plans - a.plans);
  if (!pts.length) return '';
  const dots = pts.map((l, i) => {
    const [x, y] = mapXY(...LOC_COORDS[l.city]);
    const r = Math.min(10, 4.5 + Math.sqrt(l.plans) * 1.4);
    const label = LANG === 'zh' && LOC_CITY[l.city] ? LOC_CITY[l.city][3] : l.city;
    const anchor = Number(x) > 880 ? 'end' : 'start';
    const lx = Number(x) + (anchor === 'end' ? -(r + 5) : r + 5);
    return `<g class="dc-point${i === 0 ? ' active' : ''}" data-dc="${i}" data-x="${(Number(x)/10).toFixed(1)}" data-y="${((Number(y)-28)/4.4).toFixed(1)}" tabindex="0" role="button" aria-label="${esc(formatLocation(l.city))}，点击查看套餐"><title>${esc(formatLocation(l.city))} · ${l.plans} 个套餐，点击查看</title><circle class="dc-halo" cx="${x}" cy="${y}" r="${(r * 2.1).toFixed(1)}"/><circle class="dc-dot" cx="${x}" cy="${y}" r="${r.toFixed(1)}"/><text class="dc-label" x="${lx.toFixed(1)}" y="${(Number(y) + 4).toFixed(1)}" text-anchor="${anchor}">${esc(label)}</text></g>`;
  }).join('');
  const info = (l) => `<b>${esc(formatLocation(l.city))}</b>
    <span>${esc((l.providers || []).join('、'))}</span>
    <span>${l.plans} 个套餐 · ${l.inStock} 个在售</span>
    <a href="/products?locations=${encodeURIComponent(l.city)}">查看套餐 →</a>`;
  return `<div class="section section-head"><h2>数据中心分布</h2><span class="muted">${pts.length} 个机房位置 · 点击城市查看套餐</span></div>
    <div class="panel dc-map-panel">
      <svg class="dc-map" viewBox="0 28 1000 440" role="img" aria-label="数据中心分布地图">
        ${WORLD_PATHS.map(d => `<path class="dc-land" d="${d}"/>`).join('')}${dots}
      </svg>
      <div class="dc-tip" id="dcTip" hidden></div>
      <div class="dc-info" id="dcInfo">${info(pts[0])}</div>
    </div>
    <script type="application/json" id="dcData">${JSON.stringify(pts).replace(/</g, '\\u003c')}<\/script>`;
}
function bindDcMap(view) {
  const dataEl = view.querySelector('#dcData');
  const infoEl = view.querySelector('#dcInfo');
  if (!dataEl || !infoEl) return;
  let pts = [];
  try { pts = JSON.parse(dataEl.textContent); } catch { return; }
  const tipEl = view.querySelector('#dcTip');
  const show = (i, el) => {
    const l = pts[i];
    if (!l) return;
    if (tipEl && el) {
      tipEl.innerHTML = `<b>${esc(formatLocation(l.city))}</b><span>${esc((l.providers || []).join('、') || '—')}</span><span>${l.plans} 个套餐 · ${l.inStock} 个在售，点击查看</span>`;
      tipEl.style.left = el.dataset.x + '%';
      tipEl.style.top = el.dataset.y + '%';
      tipEl.hidden = false;
    }
    view.querySelectorAll('.dc-point').forEach(d => d.classList.toggle('active', Number(d.dataset.dc) === i));
    infoEl.innerHTML = `<b>${esc(formatLocation(l.city))}</b>
      <span>${esc((l.providers || []).join('、'))}</span>
      <span>${l.plans} 个套餐 · ${l.inStock} 个在售</span>
      <a href="/products?locations=${encodeURIComponent(l.city)}">查看套餐 →</a>`;
  };
  view.querySelectorAll('.dc-point').forEach(d => {
    const go = () => {
      const l = pts[Number(d.dataset.dc)];
      if (l) navigate('/products?locations=' + encodeURIComponent(l.city));
    };
    d.addEventListener('click', go);
    d.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); go(); } });
    d.addEventListener('mouseenter', () => show(Number(d.dataset.dc), d));
    d.addEventListener('mouseleave', () => { const t = view.querySelector('#dcTip'); if (t) t.hidden = true; });
    d.addEventListener('focus', () => show(Number(d.dataset.dc), d));
  });
}

async function renderDcMapPage(view) {
  const d = await api('/api/home');
  view.innerHTML = dcMapHtml(d.mapLocations) || '<div class="notice">暂无机房数据</div>';
  bindDcMap(view);
}

// ---------------- home ----------------
async function renderHome(view) {
  const d = await api('/api/home');
  const stats = d.stats || { inStock: 0, providers: 0, totalProducts: 0 };
  const section = (titleKey, items, href) => {
    const cards = items.length
      ? `<div class="grid">${items.map(p => cardHtml(p)).join('')}</div>`
      : `<div class="notice">${esc(t('homeEmpty'))}</div>`;
    return `<div class="section section-head"><h2>${esc(t(titleKey))}</h2><a href="${href}">${esc(t('viewAll'))} →</a></div>${cards}`;
  };
  view.innerHTML = `
    <div class="stats">
      ${statCardHtml(stats.providers, '商家统计')}
      ${statCardHtml(stats.totalProducts, '产品总数')}
      ${statCardHtml(stats.inStock, '在售产品')}
      ${statCardHtml(stats.subscriptions || 0, '订阅统计')}
    </div>
    ${stockEventsHtml(d.events)}
    ${section('recent', d.recent || [], '/products?sort=newest')}
    ${section('featured', d.featured || [], '/products?featured=1')}
    ${section('hotProducts', d.hot || [], '/products?sort=hot')}`;
  bindProductButtons(view);
  bindDcMap(view);
  view.querySelectorAll('[data-del-rule]').forEach(btn => {
    btn.onclick = async () => {
      try { await api('/api/rule-subscriptions/' + btn.dataset.delRule, { method: 'DELETE' }); route(); } catch (e) {}
    };
  });
  const ruleForm = document.getElementById('ruleForm');
  if (ruleForm) ruleForm.onsubmit = async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const body = { name: fd.get('name'), location: fd.get('location'), keyword: fd.get('keyword') };
    for (const k of ['max_price_year', 'max_price_month', 'min_ram_mb', 'min_cpu']) {
      const v = String(fd.get(k) || '').trim();
      if (v !== '') body[k] = Number(v);
    }
    try {
      await api('/api/rule-subscriptions', { method: 'POST', body: JSON.stringify(body) });
      route();
    } catch (err) {
      document.getElementById('ruleMsg').innerHTML = `<span class="error">${esc(errorText(err.code || err.message))}</span>`;
    }
  };
}

async function renderTopic(view, id, query) {
  const tags = await loadNavTags();
  const tag = tags.find(x => x.id === id && x.kind === 'topic');
  if (!tag) {
    view.innerHTML = `<h2>${esc(t('notFound'))}</h2><p><a href="/">${esc(t('backHome'))}</a></p>`;
    return;
  }
  query.set('topic', id);
  await renderProducts(view, query);
}

async function renderInfoPage(view, page) {
  const titles = { about: 'siteIntroLabel', contact: 'contactUs', cooperation: 'cooperation', copyright: 'copyrightNotice', privacy: 'privacy', changelog: 'changelog' };
  const bodies = { about: 'aboutBody', contact: 'contactBody', cooperation: 'coopBody', copyright: 'copyrightBody', privacy: 'privacyBody', changelog: 'changelogEmpty' };
  let extra = '';
  if (page === 'contact') {
    try {
      const c = await api('/api/footer-contact');
      const hasEmail = !!c.email, hasTg = !!c.telegram;
      if (hasEmail || hasTg) {
        extra = `<div class="panel" style="margin-top:16px">${hasEmail ? `<p><b>${esc(t('footerEmail'))}:</b> <a href="mailto:${esc(c.email)}">${esc(c.email)}</a></p>` : ''}${hasTg ? `<p><b>Telegram:</b> <a href="${esc(tgUrl(c.telegram))}" target="_blank" rel="noopener">${esc(c.telegram)}</a></p>` : ''}</div>`;
      } else {
        extra = `<div class="notice" style="margin-top:16px">${esc(t('contactNotPublic'))}</div>`;
      }
    } catch { extra = ''; }
  }
  if (page === 'cooperation' || page === 'contact') {
    extra += `<p style="margin-top:16px"><a class="btn primary" href="/messages">${esc(t('leaveMessage'))}</a></p>`;
  }
  const bodyText = page === 'about' && state.config && state.config.siteIntro ? state.config.siteIntro : page === 'changelog' && state.config && state.config.changelog ? state.config.changelog : t(bodies[page]);
  view.innerHTML = `<h1>${esc(t(titles[page]))}</h1><div class="detail"><p style="white-space:pre-line">${esc(bodyText)}</p>${extra}</div>`;
}

// Private guest message form. Submissions go only to the site owner;
// there is no public message wall.
function renderMessagePage(view) {
  view.innerHTML = `<div class="form message-form">
    <h1>${esc(t('messageTitle'))}</h1>
    <p class="muted">${esc(t('messageHint'))}</p>
    <div id="messageMsg"></div>
    <form id="guestMessageForm">
      <label>${esc(t('messageNickname'))} *</label>
      <input name="nickname" type="text" required maxlength="40" autocomplete="nickname">
      <label>${esc(t('messageContact'))} *</label>
      <input name="contact" type="text" required maxlength="120" autocomplete="email" placeholder="name@example.com / @telegram">
      <label>${esc(t('messageContent'))} *</label>
      <textarea name="content" required maxlength="2000" rows="7"></textarea>
      <input name="website" type="text" tabindex="-1" autocomplete="off" aria-hidden="true" class="message-honeypot">
      <div class="form-actions"><button class="btn primary" type="submit">${esc(t('messageSubmit'))}</button></div>
    </form>
  </div>`;
  document.getElementById('guestMessageForm').onsubmit = async (e) => {
    e.preventDefault();
    const form = e.target;
    const btn = form.querySelector('button[type="submit"]');
    const msg = document.getElementById('messageMsg');
    const fd = new FormData(form);
    btn.disabled = true;
    try {
      await api('/api/messages', { method: 'POST', body: JSON.stringify({
        nickname: String(fd.get('nickname') || '').trim(),
        contact: String(fd.get('contact') || '').trim(),
        content: String(fd.get('content') || '').trim(),
        website: String(fd.get('website') || ''),
      }) });
      form.reset();
      msg.innerHTML = `<div class="success">${esc(t('messageSent'))}</div>`;
    } catch (err) {
      msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
    } finally { btn.disabled = false; }
  };
}

// ---------------- products list ----------------
const DEFAULT_FILTERS = () => ({
  q: '', locations: [], tags: [], minPrice: '', maxPrice: '',
  cpu: '', ram: '', storage: '', traffic: '', ipv4: '', ipv6: false,
  virt: '', cpuModel: '', disk: '', port: '', inStockOnly: false,
  sort: 'price_asc', page: 1, topic: '', featured: false, quick: '',
});
let currentFilters = DEFAULT_FILTERS();

function filtersToQuery(f) {
  const p = new URLSearchParams();
  if (f.q) p.set('q', f.q);
  if (f.locations.length) p.set('locations', f.locations.join(','));
  if (f.tags.length) p.set('tags', f.tags.join(','));
  // Price inputs are in the selected display currency; the API filters
  // in USD monthly, so convert before sending.
  if (f.minPrice !== '') p.set('minPrice', (Number(f.minPrice) / fxRate(state.currency)).toFixed(4));
  if (f.maxPrice !== '') p.set('maxPrice', (Number(f.maxPrice) / fxRate(state.currency)).toFixed(4));
  if (f.cpu) p.set('cpu', f.cpu);
  if (f.ram) p.set('ram', f.ram);
  if (f.storage) p.set('storage', f.storage);
  if (f.traffic) p.set('traffic', f.traffic);
  if (f.ipv4) p.set('ipv4', f.ipv4);
  if (f.ipv6) p.set('ipv6', '1');
  if (f.virt) p.set('virt', f.virt);
  if (f.cpuModel) p.set('cpuModel', f.cpuModel);
  if (f.disk) p.set('disk', f.disk);
  if (f.port) p.set('port', f.port);
  if (f.inStockOnly) p.set('inStockOnly', '1');
  if (f.topic) p.set('topic', f.topic);
  if (f.featured) p.set('featured', '1');
  if (f.quick) p.set('quick', f.quick);
  p.set('sort', f.sort);
  p.set('page', f.page);
  return p;
}
function filtersFromQuery(query) {
  const f = DEFAULT_FILTERS();
  f.q = query.get('q') || '';
  f.locations = query.get('locations') ? query.get('locations').split(',') : [];
  f.tags = query.get('tags') ? query.get('tags').split(',') : [];
  f.minPrice = query.get('minPrice') || '';
  f.maxPrice = query.get('maxPrice') || '';
  f.cpu = query.get('cpu') || '';
  f.ram = query.get('ram') || '';
  f.storage = query.get('storage') || '';
  f.traffic = query.get('traffic') || '';
  f.ipv4 = query.get('ipv4') || '';
  f.ipv6 = query.get('ipv6') === '1';
  f.virt = query.get('virt') || '';
  f.cpuModel = query.get('cpuModel') || '';
  f.disk = query.get('disk') || '';
  f.port = query.get('port') || '';
  f.inStockOnly = query.get('inStockOnly') === '1';
  f.topic = query.get('topic') || '';
  f.featured = query.get('featured') === '1';
  f.quick = ['in', 'cn2', '9929', 'cheap'].includes(query.get('quick')) ? query.get('quick') : '';
  f.sort = query.get('sort') || 'price_asc';
  f.page = Number(query.get('page') || 1);
  return f;
}
function checkboxGroup(title, key, options, f) {
  if (!options.length) return '';
  return `<div class="filter-group"><b>${esc(title)}</b>${options.map(o => {
    const checked = (f[key] || []).includes(String(o)) ? 'checked' : '';
    return `<label><input type="checkbox" data-fgroup="${key}" value="${esc(String(o))}" ${checked}> ${esc(String(o))}</label>`;
  }).join('')}</div>`;
}
function selectGroup(title, key, options, f, allLabel) {
  if (!options.length) return '';
  return `<div class="filter-group"><b>${esc(title)}</b>
    <select data-fsel="${key}">
      <option value="">${esc(allLabel || t('all'))}</option>
      ${options.map(o => `<option value="${esc(String(o))}" ${String(f[key]) === String(o) ? 'selected' : ''}>${esc(String(o))}</option>`).join('')}
    </select></div>`;
}

async function renderProducts(view, query) {
  const f = filtersFromQuery(query);
  currentFilters = f;
  if (!state.filtersMeta) state.filtersMeta = await api('/api/filters');
  const meta = state.filtersMeta;
  const qs = filtersToQuery(f).toString();
  const data = await api('/api/products?' + qs);
  state.list = data;

  const ramOpts = (meta.ramOptions || []).map(mb => ({ v: mb, label: fmtRam(mb) }));
  const cpuOpts = (meta.cpuOptions || []).map(c => ({ v: c, label: `${c} vCPU` }));
  const tag = f.topic ? (await loadNavTags()).find(x => x.id === f.topic && x.kind === 'topic') : null;
  const pageTitle = tag ? (tag.titleKey ? t(tag.titleKey) : (tag.title || tagLabel(tag))) : t('products');
  const pageDesc = tag ? (tag.descKey ? t(tag.descKey) : (tag.desc || '')) : '';
  view.innerHTML = `<h1>${esc(pageTitle)}</h1>${pageDesc ? `<p class="muted">${esc(pageDesc)}</p>` : ''}
  <div class="list-toolbar">
    <input type="search" id="listSearch" placeholder="${esc(t('searchPh'))}" value="${esc(f.q)}">
    <label class="check-inline"><input type="checkbox" id="quickInStock" ${f.inStockOnly ? 'checked' : ''}> 只看有货</label>
    <button class="btn primary" id="toggleFilters" type="button">${esc(t('filters'))}</button>
  </div>
  ${quickChipsHtml(f.quick)}
  <div class="layout" style="flex-direction:column">
    <aside class="filters filters-wide" id="filterPanel" hidden>
      <button class="btn small" id="clearFilters">${esc(t('clearAll'))}</button>
      <div class="filter-group"><b>${esc(t('price'))} (${state.currency})</b>
        <input type="number" id="fMinPrice" placeholder="${esc(t('min'))}" value="${esc(f.minPrice)}" style="width:80px">
        –
        <input type="number" id="fMaxPrice" placeholder="${esc(t('max'))}" value="${esc(f.maxPrice)}" style="width:80px">
      </div>
      <div class="filter-group"><b>${esc(t('ram'))}</b>
        <select data-fsel="ram"><option value="">${esc(t('all'))}</option>
        ${ramOpts.map(o => `<option value="${o.v}" ${String(f.ram) === String(o.v) ? 'selected' : ''}>≥ ${o.label}</option>`).join('')}</select>
      </div>
      <div class="filter-group"><b>${esc(t('cpu'))}</b>
        <select data-fsel="cpu"><option value="">${esc(t('all'))}</option>
        ${cpuOpts.map(o => `<option value="${o.v}" ${String(f.cpu) === String(o.v) ? 'selected' : ''}>≥ ${o.label}</option>`).join('')}</select>
      </div>
      ${checkboxGroup(t('location'), 'locations', meta.locations, f)}
      ${checkboxGroup(t('tags'), 'tags', meta.tags, f)}
      ${selectGroup(t('virt'), 'virt', meta.virtualizations, f)}
      ${selectGroup(t('cpuModel'), 'cpuModel', meta.cpuModels, f)}
      ${selectGroup(t('disk'), 'disk', meta.diskTypes, f)}
      ${selectGroup(t('port'), 'port', meta.portSpeeds, f)}
      <div class="filter-group"><label><input type="checkbox" id="fInStock" ${f.inStockOnly ? 'checked' : ''}> ${esc(t('inStockOnly'))}</label></div>
      <div class="filter-group"><b>${esc(t('storage'))} (GB ≥)</b><input type="number" id="fStorage" value="${esc(f.storage)}"></div>
      <div class="filter-group"><b>${esc(t('traffic'))} (GB ≥)</b><input type="number" id="fTraffic" value="${esc(f.traffic)}"></div>
      <div class="filter-group"><b>${esc(t('ipv4Lbl'))} (≥)</b><input type="number" id="fIpv4" value="${esc(f.ipv4)}"></div>
      <div class="filter-group"><label><input type="checkbox" id="fIpv6" ${f.ipv6 ? 'checked' : ''}> ${esc(t('ipv6Lbl'))}</label></div>
    </aside>
    <section class="results">
      <div class="toolbar">
        <span class="muted"><b>${data.total}</b> ${esc(t('results'))}</span>
        <label>${esc(t('sortBy'))} <select id="sortSel">
          <option value="price_asc" ${f.sort === 'price_asc' ? 'selected' : ''}>${esc(t('priceAsc'))}</option>
          <option value="price_desc" ${f.sort === 'price_desc' ? 'selected' : ''}>${esc(t('priceDesc'))}</option>
          <option value="hot" ${f.sort === 'hot' ? 'selected' : ''}>${esc(t('hot'))}</option>
          <option value="newest" ${f.sort === 'newest' ? 'selected' : ''}>${esc(t('newest'))}</option>
          <option value="region" ${f.sort === 'region' ? 'selected' : ''}>${esc(t('region'))}</option>
        </select></label>
        <span class="view-toggle">
          <button id="viewCard" class="${state.view === 'card' ? 'active' : ''}">${esc(t('cardView'))}</button>
          <button id="viewList" class="${state.view === 'list' ? 'active' : ''}">${esc(t('listView'))}</button>
        </span>
      </div>
      <div id="resultsArea">${data.items.length
        ? (state.view === 'list' ? tableHtml(data.items) : `<div class="grid">${data.items.map(cardHtml).join('')}</div>`)
        : `<div class="notice">${esc(t('noResults'))}<br>${esc(t('noResultsHint'))}</div>`}</div>
      ${data.pages > 1 ? `<div class="pagination">
        <button id="prevPage" ${data.page <= 1 ? 'disabled' : ''}>← ${esc(t('prev'))}</button>
        <span>${esc(t('page'))} ${data.page} / ${data.pages}</span>
        <button id="nextPage" ${data.page >= data.pages ? 'disabled' : ''}>${esc(t('next'))} →</button>
      </div>` : ''}
    </section>
  </div>`;
  bindProductButtons(view);

  const listHash = () => (f.topic ? '/topic/' + encodeURIComponent(f.topic) : '/products') + '?' + filtersToQuery(f).toString();
  const apply = () => {
    f.page = 1;
    navigate(listHash());
  };
  view.querySelectorAll('[data-fgroup]').forEach(c => {
    c.onchange = () => {
      const key = c.dataset.fgroup;
      const arr = f[key];
      const i = arr.indexOf(c.value);
      if (c.checked && i < 0) arr.push(c.value);
      if (!c.checked && i >= 0) arr.splice(i, 1);
      apply();
    };
  });
  view.querySelectorAll('[data-fsel]').forEach(s => {
    s.onchange = () => { f[s.dataset.fsel] = s.value; apply(); };
  });
  const numBind = (id, key) => {
    const el = document.getElementById(id);
    if (el) el.onchange = () => { f[key] = el.value; apply(); };
  };
  numBind('fMinPrice', 'minPrice'); numBind('fMaxPrice', 'maxPrice');
  numBind('fStorage', 'storage'); numBind('fTraffic', 'traffic'); numBind('fIpv4', 'ipv4');
  const inStock = document.getElementById('fInStock');
  if (inStock) inStock.onchange = () => { f.inStockOnly = inStock.checked; apply(); };
  const ipv6 = document.getElementById('fIpv6');
  if (ipv6) ipv6.onchange = () => { f.ipv6 = ipv6.checked; apply(); };
  document.getElementById('quickInStock').onchange = (e) => { f.inStockOnly = e.target.checked; apply(); };
  document.getElementById('toggleFilters').onclick = () => { const p = document.getElementById('filterPanel'); p.hidden = !p.hidden; };
  const listSearch = document.getElementById('listSearch');
  listSearch.onchange = () => { f.q = listSearch.value.trim(); apply(); };
  document.getElementById('clearFilters').onclick = () => { f.quick = ''; navigate(f.topic ? '/topic/' + encodeURIComponent(f.topic) : '/products'); };
  view.querySelectorAll('.quick-chip').forEach(chip => {
    chip.onclick = (e) => {
      e.preventDefault();
      const k = new URLSearchParams((chip.getAttribute('href') || '').split('?')[1] || '').get('quick') || '';
      f.quick = f.quick === k ? '' : k; // click again to clear
      apply();
    };
  });
  document.getElementById('sortSel').onchange = (e) => { f.sort = e.target.value; apply(); };
  document.getElementById('viewCard').onclick = () => { state.view = 'card'; localStorage.setItem('sim_view', 'card'); route(true); };
  document.getElementById('viewList').onclick = () => { state.view = 'list'; localStorage.setItem('sim_view', 'list'); route(true); };
  const prev = document.getElementById('prevPage');
  if (prev) prev.onclick = () => { f.page = Math.max(1, f.page - 1); navigate(listHash()); };
  const next = document.getElementById('nextPage');
  if (next) next.onclick = () => { f.page = f.page + 1; navigate(listHash()); };
}

// ---------------- product detail ----------------
async function renderProductDetail(view, id) {
  const p = await api('/api/products/' + id);
  const others = await api(`/api/products?provider=${encodeURIComponent(p.provider_slug)}&limit=6&sort=hot`).catch(() => ({ items: [] }));
  const basePrice = p.price_month ?? (p.price_year != null ? p.price_year / 12 : null);
  const [samePrice, sameRegion, sameSpec] = await Promise.all([
    basePrice ? api(`/api/products?minPrice=${(basePrice * 0.8).toFixed(2)}&maxPrice=${(basePrice * 1.2).toFixed(2)}&limit=8&sort=price_asc`).catch(() => ({ items: [] })) : { items: [] },
    (p.locations || []).length ? api(`/api/products?locations=${encodeURIComponent(p.locations[0])}&limit=8&sort=hot`).catch(() => ({ items: [] })) : { items: [] },
    (p.cpu || p.ram_mb) ? api(`/api/products?${p.cpu ? 'cpu=' + p.cpu + '&' : ''}${p.ram_mb ? 'ram=' + p.ram_mb + '&' : ''}limit=8&sort=price_asc`).catch(() => ({ items: [] })) : { items: [] },
  ]);
  const relTabs = [
    [t('providerProducts'), others, false],
    ['同价位套餐', samePrice, true],
    ['同地区套餐', sameRegion, true],
    ['同配置套餐', sameSpec, true],
  ].map(([title, list, compare]) => [title, (list.items || []).filter(o => o.id !== p.id).slice(0, 4), compare]).filter(([, items]) => items.length);
  const cell = (label, value) => `<div class="spec-cell"><div class="muted spec-cell-label">${esc(label)}</div><b>${value}</b></div>`;
  const locChip = (c, i, arr) => `<span class="tag tag-loc">${esc(formatLocGrouped(arr, true)[i])}</span>`;
  view.innerHTML = `<p><a href="/products">← ${esc(t('products'))}</a></p>
  <div class="detail">
    <div style="display:flex;justify-content:space-between;align-items:center">
      <span>${p.featured ? `<span class="tag tag-featured">推荐</span>` : ''}</span>
      <span class="card-row1-right">${p.featured ? `<span class="tag tag-featured">推荐</span>` : ''}${stockBadge(p)}</span>
    </div>
    <h1 class="detail-name">${esc(p.name)}</h1>
    <a class="tag tag-provider" href="/provider/${esc(p.provider_slug)}">${esc(p.provider_name)}</a>
    <h3 style="margin:20px 0 4px">${esc(t('priceLbl'))}</h3>
    <div class="price">${priceHtml(p)}${p.original_price != null ? `<span class="orig">${esc(t('original'))}: ${p.original_price} ${esc(p.original_currency || '')}/${esc(p.original_period || '')}</span>` : ''}</div>
    <h3 style="margin:20px 0 10px">${esc(t('details'))}</h3>
    <div style="display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:10px">
      ${cell(t('cpuLbl'), p.cpu ? p.cpu + ' vCPU' : '—')}
      ${cell(t('ramLbl'), fmtRam(p.ram_mb))}
      ${cell(t('storageLbl'), fmtGB(p.storage_gb) + (p.disk_type ? ' ' + esc(p.disk_type) : ''))}
      ${cell(t('portLbl'), p.port_speed ? esc(p.port_speed) : '—')}
      ${cell(t('trafficLbl'), p.traffic_unlimited ? t('unlimited') : fmtGB(p.traffic_gb))}
      ${cell(t('ipv4Lbl'), p.ipv4 != null ? String(p.ipv4) : '—')}
      ${cell(t('ipv6Lbl'), p.ipv6 != null ? String(p.ipv6) : '—')}
      ${cell(t('containerTypeLbl'), p.virtualization ? esc(p.virtualization) : '—')}
      ${cell(t('cpuModelLbl'), p.cpu_model ? esc(p.cpu_model) : '—')}
      ${cell(t('archLbl'), p.arch ? esc(p.arch) : '—')}
      ${cell(t('diskLbl'), p.disk_type ? esc(p.disk_type) : '—')}
      ${cell(t('testIp'), esc(p.test_ip || '—'))}
      ${cell('订阅统计', String(p.sub_count || 0))}
      ${cell('浏览统计', String(p.views || 0))}
    </div>
    <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap;margin-top:16px">
      <span class="muted">${esc(t('locations'))}</span>
      ${(p.locations || []).length ? (p.locations || []).map(locChip).join('') : '—'}
    </div>
    ${customTagsHtml(p)}
    <div style="display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:10px;margin-top:18px;border-top:1px solid var(--border);padding-top:14px">
      <span class="muted">${esc(t('updatedAt'))} ${esc(fmtProjectTime(p.updated_at))}</span>
      <div class="card-actions">${buyButtonHtml(p)}${subscribeButtonHtml(p)}${tgButtonHtml(p)}</div>
    </div>
    ${p.provider_payment ? `<p class="muted" style="margin-top:12px">支持支付：${esc(p.provider_payment)}</p>` : ''}
    ${p.provider_description ? `<p class="muted" style="margin-top:12px">${esc(p.provider_description)}</p>` : ''}
  </div>
  <div class="detail" style="margin-top:16px;display:flex;justify-content:space-between;align-items:center">
    <b>${esc(t('providers'))}</b>
    <a href="/provider/${esc(p.provider_slug)}">${esc(p.provider_name)} →</a>
  </div>
  ${relTabs.length ? `<div style="display:flex;gap:22px;border-bottom:1px solid var(--border);margin:20px 0 14px;flex-wrap:wrap">
    ${relTabs.map(([title], i) => `<button type="button" data-rel-tab="${i}" style="border:0;background:none;cursor:pointer;font-size:16px;padding:8px 2px;${i === 0 ? 'color:#059669;font-weight:700;border-bottom:2px solid #059669' : 'color:#6b7280'}">${esc(title)}</button>`).join('')}
  </div>
  ${relTabs.map(([, items, compare], i) => `<div class="grid" data-rel-panel="${i}" ${i ? 'hidden' : ''}>${items.map(o => cardHtml(o, { compare })).join('')}</div>`).join('')}` : ''}`;
  bindProductButtons(view);
  view.querySelectorAll('[data-rel-tab]').forEach(btn => {
    btn.onclick = () => {
      view.querySelectorAll('[data-rel-tab]').forEach(b => { b.style.color = '#6b7280'; b.style.fontWeight = ''; b.style.borderBottom = ''; });
      btn.style.color = '#059669'; btn.style.fontWeight = '700'; btn.style.borderBottom = '2px solid #059669';
      view.querySelectorAll('[data-rel-panel]').forEach(panel => { panel.hidden = panel.dataset.relPanel !== btn.dataset.relTab; });
    };
  });
}

// ---------------- providers ----------------
async function renderProviders(view) {
  const d = await api('/api/providers');
  const items = [...(d.items || [])].sort((a, b) =>
    (a.name || '').localeCompare(b.name || '', 'en', { sensitivity: 'base' }));
  if (!items.length) {
    view.innerHTML = `<h1>${esc(t('providers'))}</h1><p>${esc(t('noProviders'))}</p>`;
    return;
  }
  const cols = d.columns === 5 ? 5 : 4;
  const letterOf = (pr) => {
    const first = (pr.name || '#').trim().charAt(0).toUpperCase();
    return /[A-Z]/.test(first) ? first : '#';
  };
  const groups = new Map();
  items.forEach(pr => {
    const letter = letterOf(pr);
    if (!groups.has(letter)) groups.set(letter, []);
    groups.get(letter).push(pr);
  });
  const letters = [...groups.keys()].sort((a, b) =>
    (a === '#' ? 1 : 0) - (b === '#' ? 1 : 0) || a.localeCompare(b));
  const logoHtml = (pr) => {
    let src = pr.logo_url || '';
    if (!src && pr.website) {
      try { src = 'https://www.google.com/s2/favicons?domain=' + encodeURIComponent(new URL(pr.website).hostname) + '&sz=64'; } catch {}
    }
    return src
      ? `<img src="${esc(src)}" alt="" loading="lazy" onerror="this.outerHTML='<span class=\\'provider-logo-fallback\\'>${esc((pr.name || '?')[0])}</span>'">`
      : `<span class="provider-logo-fallback">${esc((pr.name || '?')[0])}</span>`;
  };
  const cardHtml2 = (pr) => `<a class="provider-rect-card" data-name="${esc((pr.name || '').toLowerCase())}" href="/provider/${esc(pr.slug)}">
      ${logoHtml(pr)}<b>${esc(pr.name)}</b>
    </a>`;
  view.innerHTML = `<h1>${esc(t('providers'))}</h1>
  <div class="providers-tools">
    <input class="providers-search" type="search" placeholder="搜索商家…" data-provider-search>
    <div class="providers-index">${'ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('').map(ch =>
      `<button type="button" data-letter="${ch}" class="${groups.has(ch) ? 'has' : ''}" ${groups.has(ch) ? '' : 'disabled'}>${ch}</button>`).join('')}${groups.has('#') ? '<button type="button" data-letter="#" class="has">#</button>' : ''}</div>
  </div>
  ${letters.map(letter => `<div data-letter-group="${esc(letter)}">
    <div class="providers-letter" id="providers-${esc(letter)}">${esc(letter)}</div>
    <div class="providers-cards cols-${cols}">${groups.get(letter).map(cardHtml2).join('')}</div>
  </div>`).join('')}
  <p class="muted" data-provider-empty hidden>${esc(t('noResults'))}</p>`;
  view.querySelectorAll('[data-letter]').forEach(b => {
    b.onclick = () => {
      const el = document.getElementById('providers-' + b.dataset.letter);
      if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    };
  });
  const search = view.querySelector('[data-provider-search]');
  search.addEventListener('input', () => {
    const q = search.value.trim().toLowerCase();
    let any = false;
    view.querySelectorAll('[data-letter-group]').forEach(group => {
      let groupAny = false;
      group.querySelectorAll('[data-name]').forEach(card => {
        const show = !q || card.dataset.name.includes(q);
        card.hidden = !show;
        if (show) groupAny = true;
      });
      group.hidden = !groupAny;
      if (groupAny) any = true;
    });
    view.querySelector('[data-provider-empty]').hidden = any;
  });
}
async function renderProviderDetail(view, slug) {
  const pr = await api('/api/providers/' + encodeURIComponent(slug));
  const products = pr.products || [];
  // Datacenter locations aggregated from this provider's products,
  // grouped by country with flags: 🇺🇸 美国 洛杉矶、西雅图…
  const allLocs = [...new Set(products.flatMap(p => p.locations || []))];
  const locText = allLocs.length ? formatLocGrouped(allLocs).join('、') : '';
  const PAY_ICONS = {
    'PayPal': 'paypal.com', '支付宝': 'alipay.com', '微信': 'weixin.qq.com',
    'Visa': 'visa.com', 'Mastercard': 'mastercard.com', 'USDT': 'tether.to', '银联': 'unionpayintl.com',
  };
  const payHtml = (pr.payment_methods || '').split(/\s+/).filter(Boolean).map(m => {
    const domain = PAY_ICONS[m];
    return `<span>${domain ? `<img src="https://www.google.com/s2/favicons?domain=${domain}&sz=64" alt="" loading="lazy" onerror="this.remove()">` : ''}${esc(m)}</span>`;
  }).join('');
  const contactParts = [];
  if (pr.website) contactParts.push('官网工单');
  if (tgUrl(pr.telegram)) contactParts.push(`Telegram <a href="${esc(tgUrl(pr.telegram))}" target="_blank" rel="noopener">${esc(pr.telegram)}</a>`);
  if (pr.contact_email) contactParts.push(`邮箱 <a href="mailto:${esc(pr.contact_email)}">${esc(pr.contact_email)}</a>`);
  const row = (label, html) => html
    ? `<div class="provider-info-row"><div class="provider-info-label">${label}</div><div>${html}</div></div>` : '';
  view.innerHTML = `<p><a href="/providers">← ${esc(t('providers'))}</a></p>
  <div class="detail">
    <div class="head">
      ${pr.logo_url ? `<img src="${esc(pr.logo_url)}" alt="" onerror="this.outerHTML='<span class=\\'provider-logo-fallback\\' style=\\'width:48px;height:48px;font-size:20px;flex:none\\'>${esc((pr.name || '?')[0])}</span>'">` : `<span class="provider-logo-fallback" style="width:48px;height:48px;font-size:20px;flex:none">${esc((pr.name || '?')[0])}</span>`}
      <div><h1 style="margin:0">${esc(pr.name)}</h1>
      <div class="muted">${[pr.company, pr.founded ? esc(t('foundedYear')) + ' ' + pr.founded : '', pr.rating ? '评分 ' + pr.rating : ''].filter(Boolean).join(' · ')}</div></div>
      ${pr.website ? `<a class="btn" style="margin-inline-start:auto" href="${esc(pr.website)}" target="_blank" rel="noopener">${esc(t('website'))} ↗</a>` : ''}
    </div>
    <div class="provider-info">
      ${row('商家介绍', pr.description ? esc(pr.description) : '')}
      ${row('机房位置', locText ? esc(locText) : '')}
      ${row('付款方式', payHtml ? `<div class="provider-pay">${payHtml}</div>` : '')}
      ${row('联系方式', contactParts.join(' · '))}
      ${row('退款政策', pr.refund_policy ? esc(pr.refund_policy) : '')}
    </div>
  </div>
  <div class="section"><h2>${esc(t('providerProducts'))}</h2></div>
  <div class="grid">${products.map(cardHtml).join('')}</div>`;
  bindProductButtons(view);
}

// ---------------- compare ----------------
async function renderComparePage(view) {
  const ids = [...state.compare];
  if (ids.length < 2) {
    view.innerHTML = `<h1>${esc(t('compareTitle'))}</h1><div class="notice">${esc(t('compareEmpty'))}</div>
    <p><a class="btn primary" href="/products">${esc(t('products'))} →</a></p>`;
    return;
  }
  const items = [];
  for (const id of ids) { try { items.push(await api('/api/products/' + id)); } catch {} }
  const rows = [
    [t('providers'), p => esc(p.provider_name)],
    [t('priceLbl'), p => priceText(p)],
    [t('stock'), p => p.stock === 'in' ? t('inStock') : p.stock === 'out' ? t('outOfStock') : (p.stock === 'need_login' || p.stock === 'need_verify') ? t(p.stock === 'need_verify' ? 'needVerifyStock' : 'needLoginStock') : t('unknownStock')],
    [t('cpuLbl'), p => p.cpu != null ? `${p.cpu} vCPU` : '—'],
    [t('ramLbl'), p => fmtRam(p.ram_mb)],
    [t('storageLbl'), p => fmtGB(p.storage_gb)],
    [t('trafficLbl'), p => p.traffic_unlimited ? t('unlimited') : fmtGB(p.traffic_gb)],
    [t('ipv4Lbl'), p => p.ipv4 != null ? String(p.ipv4) : '—'],
    [t('ipv6Lbl'), p => p.ipv6 != null ? String(p.ipv6) : '—'],
    [t('virtLbl'), p => p.virtualization || '—'],
    [t('cpuModelLbl'), p => p.cpu_model || '—'],
    [t('diskLbl'), p => p.disk_type || '—'],
    [t('portLbl'), p => p.port_speed || '—'],
    [t('locations'), p => esc(locSummary(p.locations))],
    [t('tags'), p => (p.tags || []).join(', ') || '—'],
  ];
  const header = items.map(p => `<th><a href="/product/${p.id}">${esc(p.name)}</a><br>
    <span class="muted">${esc(p.provider_name)}</span><br>
    <button class="btn small" data-uncompare="${p.id}">${esc(t('compareRemove'))}</button></th>`).join('');
  const body = rows.map(([label, fn]) => {
    const vals = items.map(fn);
    const allSame = vals.every(v => v === vals[0]);
    return `<tr><th>${esc(label)}</th>${vals.map(v => `<td class="${allSame ? '' : 'diff'}">${v}</td>`).join('')}</tr>`;
  }).join('');
  view.innerHTML = `<h1>${esc(t('compareTitle'))}</h1>
  <p><button class="btn small" id="clearCmp">${esc(t('clearCompare'))}</button></p>
  <div class="table-scroll"><table class="compare-table"><thead><tr><th></th>${header}</tr></thead><tbody>${body}</tbody></table></div>`;
  view.querySelectorAll('[data-uncompare]').forEach(b => {
    b.onclick = () => {
      state.compare.delete(Number(b.dataset.uncompare));
      localStorage.setItem('sim_compare', JSON.stringify([...state.compare]));
      route(true);
    };
  });
  document.getElementById('clearCmp').onclick = () => {
    state.compare.clear();
    localStorage.setItem('sim_compare', '[]');
    route(true);
  };
}

// ---------------- auth pages ----------------
let turnstileWidgetId = null;
function loadTurnstileScript() {
  return new Promise((resolve) => {
    if (window.turnstile) return resolve();
    const s = document.createElement('script');
    s.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
    s.async = true; s.defer = true;
    s.onload = () => resolve();
    s.onerror = () => resolve();
    document.head.appendChild(s);
  });
}
async function renderTurnstile(containerId, siteKey) {
  const el = document.getElementById(containerId);
  if (!el) return null;
  if (!siteKey) return null;
  await loadTurnstileScript();
  if (!window.turnstile) return null;
  try {
    turnstileWidgetId = window.turnstile.render('#' + containerId, { sitekey: siteKey });
    return turnstileWidgetId;
  } catch { return null; }
}
function turnstileToken() {
  try {
    if (window.turnstile && turnstileWidgetId !== null) return window.turnstile.getResponse(turnstileWidgetId);
  } catch {}
  return '';
}
function resetTurnstile() {
  try {
    if (window.turnstile && turnstileWidgetId !== null) window.turnstile.reset(turnstileWidgetId);
  } catch {}
}
function loadGoogleScript() {
  return new Promise((resolve) => {
    if (window.google && window.google.accounts) return resolve();
    const s = document.createElement('script');
    s.src = 'https://accounts.google.com/gsi/client';
    s.async = true; s.defer = true;
    s.onload = () => resolve();
    s.onerror = () => resolve();
    document.head.appendChild(s);
  });
}
async function renderGoogleButton(containerId, clientId, onCredential) {
  const el = document.getElementById(containerId);
  if (!el || !clientId) return;
  await loadGoogleScript();
  if (!window.google || !window.google.accounts) return;
  try {
    window.google.accounts.id.initialize({
      client_id: clientId,
      callback: async (resp) => {
        if (onCredential) { onCredential(resp.credential); return; }
        try {
          const d = await api('/api/auth/google', { method: 'POST', body: JSON.stringify({ credential: resp.credential }) });
          setUser(d.user, d.token);
          navigate('/');
          route();
        } catch (e) { alert(e.code || e.message); }
      },
    });
    window.google.accounts.id.renderButton(el, { theme: 'outline', size: 'large', width: 320 });
  } catch {}
}

function errorText(code) {
  const map = {
    invalid_email: 'invalidEmail', password_too_short: 'passwordTooShort',
    email_taken: 'emailTaken', invalid_credentials: 'invalidCredentials',
    invalid_code: 'invalidCode', code_expired: 'codeExpired', code_locked: 'codeLocked',
    email_not_configured: 'emailNotConfigured',
    email_send_failed: 'emailSendFailed', already_verified: 'alreadyVerified', email_not_verified: 'emailNotVerified',
    already_bound: 'alreadyBound', already_bound_other: 'alreadyBoundOther', not_bound: 'notBoundError',
    telegram_not_configured: 'tgNotConfigured', telegram_proof_invalid: 'telegramProofInvalid',
    telegram_proof_not_found: 'telegramProofNotFound', telegram_proof_expired: 'telegramProofExpired',
    google_not_bound: 'googleNotBound', telegram_not_bound: 'telegramNotBound',
    username_readonly: 'usernameReadonly', name_taken: 'usernameTaken', username_required: 'usernameRequired', invalid_username: 'invalidUsername', code_too_frequent: 'codeTooFrequent',
    account_not_found: 'accountNotFound',
    turnstile_failed: 'turnstileFailed', turnstile_not_configured: 'turnstileNotConfigured',
    needs_contact: 'needsContact', message_fields_required: 'messageFieldsRequired', message_too_long: 'messageTooLong', message_too_frequent: 'messageTooFrequent', login_required: 'loginRequired', admin_required: 'adminRequired',
    google_not_configured: 'google', invalid_google_token: 'google',
  };
  return t(map[code] || code) === code ? code : t(map[code] || code);
}

// Register form: keep the username in sync with the email prefix until
// the user edits the username by hand.
function bindRegisterNameAutofill(form) {
  const nameInput = form.querySelector('input[name="name"]');
  const emailInput = form.querySelector('input[name="email"]');
  if (!nameInput || !emailInput) return;
  let nameTouched = false;
  nameInput.addEventListener('input', () => { nameTouched = true; });
  emailInput.addEventListener('input', () => {
    if (nameTouched) return;
    nameInput.value = emailInput.value.split('@')[0];
  });
}

async function renderAuthPage(view, mode) {
  const cfg = await loadConfig();
  const isLogin = mode === 'login';
  const turnstileOff = !cfg.turnstileConfigured;
  view.innerHTML = `<div class="form">
    <h1>${esc(isLogin ? t('loginTitle') : t('registerTitle'))}</h1>
    <div id="authMsg"></div>
    ${!isLogin && turnstileOff ? `<div class="notice">${esc(t('turnstileNotConfigured'))}</div>` : ''}
    <form id="authForm">
      ${isLogin ? '' : `<label>${esc(t('username'))} *</label><input name="name" type="text" required autocomplete="username">`}
      ${isLogin ? `<label>${esc(t('loginId'))} *</label><input name="login" type="text" required autocomplete="username">`
        : `<label>${esc(t('email'))} *</label><input name="email" type="email" required autocomplete="email">`}
      <label>${esc(t('password'))} *</label><input name="password" type="password" required${isLogin ? '' : ' minlength="8"'} autocomplete="${isLogin ? 'current-password' : 'new-password'}">
      ${cfg.turnstileSiteKey ? `<div id="turnstileBox" style="margin:14px 0"></div>` : ''}
      <button class="btn primary" type="submit" style="width:100%;margin-top:8px" ${!isLogin && turnstileOff ? 'disabled' : ''}>
        ${esc(isLogin ? t('loginTitle') : t('registerTitle'))}</button>
    </form>
    ${cfg.googleClientId ? `<div style="margin:16px 0;text-align:center"><div id="googleBtn"></div><p class="muted">${esc(t('googleLogin'))}</p></div>` : ''}
    ${isLogin && cfg.telegramLoginAvailable ? `<div style="margin:16px 0;text-align:center">
      <button class="btn" type="button" id="tgLoginBtn">${esc(t('telegramLogin'))}</button>
      <div id="tgLoginBox" hidden style="margin-top:12px;text-align:left">
        <p class="bind-hint muted"></p>
        <button class="btn primary" type="button" id="tgLoginConfirm" style="width:100%">${esc(t('tgSentLogin'))}</button>
      </div>
      <div id="tgLoginMsg" style="margin-top:8px"></div>
    </div>` : ''}
    <p style="margin-top:14px">${esc(isLogin ? t('registerFirst') : t('loginFirst'))}
      <a href="/${isLogin ? 'register' : 'login'}">${esc(isLogin ? t('register') : t('login'))}</a></p>
    ${isLogin ? `<p style="margin-top:8px"><a href="#" id="forgotLink">${esc(t('forgotPassword'))}</a></p>` : ''}
  </div>`;
  if (cfg.turnstileSiteKey) await renderTurnstile('turnstileBox', cfg.turnstileSiteKey);
  if (cfg.googleClientId) await renderGoogleButton('googleBtn', cfg.googleClientId);
  // Register: pre-fill the username with the email prefix. The username
  // follows the email until the user edits it by hand; a hand-edited
  // username is never overwritten by later email changes.
  if (!isLogin) bindRegisterNameAutofill(document.getElementById('authForm'));
  // Telegram login (Bot proof-code flow, same mechanism as TG binding).
  if (isLogin && cfg.telegramLoginAvailable) {
    let tgLoginCode = '';
    document.getElementById('tgLoginBtn').onclick = async () => {
      const box = document.getElementById('tgLoginBox');
      const msg = document.getElementById('tgLoginMsg');
      try {
        const d = await api('/api/auth/telegram/start', { method: 'POST', body: JSON.stringify({}) });
        tgLoginCode = d.login_code;
        box.hidden = false;
        box.querySelector('.bind-hint').textContent =
          t('tgLoginHint').replace('{bot}', d.bot_username ? '@' + d.bot_username : 'Bot').replace('{code}', tgLoginCode);
        msg.innerHTML = '';
      } catch (e) {
        msg.innerHTML = `<div class="error">${esc(errorText(e.code || e.message))}</div>`;
      }
    };
    document.getElementById('tgLoginConfirm').onclick = async () => {
      if (!tgLoginCode) return;
      const msg = document.getElementById('tgLoginMsg');
      try {
        const d = await api('/api/auth/telegram/confirm', { method: 'POST', body: JSON.stringify({ login_code: tgLoginCode }) });
        setUser(d.user, d.token);
        navigate('/');
        route();
      } catch (e) {
        msg.innerHTML = `<div class="error">${esc(errorText(e.code || e.message))}</div>`;
      }
    };
  }
  // Step 2: email verification code entry (shared by register + unverified login).
  function showVerifyStep(email) {
    const h1 = view.querySelector('h1');
    if (h1) h1.textContent = t('verifyEmailTitle');
    const msg = document.getElementById('authMsg');
    msg.innerHTML = `<div class="success">${esc(t('codeSent').replace('{email}', email))}</div>`;
    const form = document.getElementById('authForm');
    form.outerHTML = `<form id="verifyForm">
      <p class="muted">${esc(email)}</p>
      <label>${esc(t('verificationCode'))} *</label>
      <input name="code" type="text" inputmode="numeric" maxlength="6" required autocomplete="one-time-code">
      <button class="btn primary" type="submit" style="width:100%;margin-top:8px">${esc(t('verifyCode'))}</button>
      <p style="margin-top:14px"><a href="#" id="resendCodeLink">${esc(t('resendCode'))}</a></p>
    </form>`;
    document.getElementById('verifyForm').onsubmit = async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      try {
        const d = await api('/api/auth/verify-email', { method: 'POST', body: JSON.stringify({ email, code: fd.get('code') }) });
        setUser(d.user, d.token);
        navigate('/');
        route();
      } catch (err) {
        msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
      }
    };
    document.getElementById('resendCodeLink').onclick = async (e) => {
      e.preventDefault();
      try {
        await api('/api/auth/resend-verification', { method: 'POST', body: JSON.stringify({ email }) });
        msg.innerHTML = `<div class="success">${esc(t('codeSent').replace('{email}', email))}</div>`;
      } catch (err) {
        msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
      }
    };
  }
  // Forgot password: send a reset code to the registered email, then
  // set a new password behind the code. Same step-swap pattern as the
  // email verification step above.
  function showForgotStep() {
    const h1 = view.querySelector('h1');
    if (h1) h1.textContent = t('forgotPassword');
    const msg = document.getElementById('authMsg');
    msg.innerHTML = '';
    const form = document.getElementById('authForm');
    form.outerHTML = `<form id="forgotForm">
      <p class="muted">${esc(t('forgotHint'))}</p>
      <label>${esc(t('loginId'))} *</label>
      <input name="account" type="text" required autocomplete="username">
      <button class="btn" type="button" id="sendForgotCodeBtn" style="width:100%;margin-top:8px">${esc(t('sendCode'))}</button>
      <div id="forgotResetBox" hidden>
        <label>${esc(t('verificationCode'))} *</label>
        <input name="code" type="text" inputmode="numeric" maxlength="6" required autocomplete="one-time-code">
        <label>${esc(t('newPassword'))} *</label>
        <input name="password" type="password" required minlength="8" autocomplete="new-password">
        <label>${esc(t('confirmPassword'))} *</label>
        <input name="confirm" type="password" required minlength="8" autocomplete="new-password">
        <button class="btn primary" type="submit" style="width:100%;margin-top:8px">${esc(t('resetPassword'))}</button>
        <p style="margin-top:14px"><a href="#" id="resendForgotCodeLink">${esc(t('resendCode'))}</a></p>
      </div>
      <p style="margin-top:14px"><a href="#" id="backToLoginLink">${esc(t('backToLogin'))}</a></p>
    </form>`;
    let account = '';
    async function sendForgotCode() {
      account = document.querySelector('#forgotForm input[name="account"]').value.trim();
      if (!account) return;
      try {
        const d = await api('/api/auth/forgot/code', { method: 'POST', body: JSON.stringify({ account, turnstileToken: turnstileToken() }) });
        msg.innerHTML = `<div class="success">${esc(t('resetCodeSent').replace('{email}', d.email))}</div>`;
        document.getElementById('forgotResetBox').hidden = false;
      } catch (err) {
        msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
        resetTurnstile();
      }
    }
    document.getElementById('sendForgotCodeBtn').onclick = sendForgotCode;
    document.getElementById('resendForgotCodeLink').onclick = async (e) => {
      e.preventDefault();
      await sendForgotCode();
    };
    document.getElementById('backToLoginLink').onclick = (e) => {
      e.preventDefault();
      route(true);
    };
    document.getElementById('forgotForm').onsubmit = async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      if (fd.get('password') !== fd.get('confirm')) {
        msg.innerHTML = `<div class="error">${esc(t('passwordMismatch'))}</div>`;
        return;
      }
      try {
        await api('/api/auth/forgot/reset', { method: 'POST', body: JSON.stringify({ account, code: fd.get('code'), password: fd.get('password') }) });
        msg.innerHTML = `<div class="success">${esc(t('passwordReset'))}</div>`;
        document.getElementById('forgotForm').outerHTML = `<p style="margin-top:14px"><a href="#" id="backToLoginLink2">${esc(t('backToLogin'))}</a></p>`;
        document.getElementById('backToLoginLink2').onclick = (ev) => { ev.preventDefault(); route(true); };
      } catch (err) {
        msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
      }
    };
  }
  const forgotLink = document.getElementById('forgotLink');
  if (forgotLink) forgotLink.onclick = (e) => { e.preventDefault(); showForgotStep(); };
  document.getElementById('authForm').onsubmit = async (e) => {
    e.preventDefault();
    const msg = document.getElementById('authMsg');
    const fd = new FormData(e.target);
    const body = { password: fd.get('password'), turnstileToken: turnstileToken() };
    if (isLogin) body.login = fd.get('login');
    else { body.email = fd.get('email'); body.name = fd.get('name'); }
    try {
      const d = await api(isLogin ? '/api/auth/login' : '/api/auth/register', { method: 'POST', body: JSON.stringify(body) });
      if (d.needsVerification) { showVerifyStep(d.email); return; }
      setUser(d.user, d.token);
      navigate('/');
      route();
    } catch (err) {
      // The server returns the account email with email_not_verified so
      // the verify step works even when the user logged in by username.
      if (err.code === 'email_not_verified') { showVerifyStep((err.data && err.data.email) || body.login || body.email); return; }
      msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
      resetTurnstile();
    }
  };
}

// ---------------- account ----------------
async function renderAccount(view, query) {
  if (!state.user) {
    view.innerHTML = `<div class="notice">${esc(t('loginRequired'))}</div><p><a class="btn primary" href="/login">${esc(t('goLogin'))}</a></p>`;
    return;
  }
  const [subs, notes, rules] = await Promise.all([
    api('/api/subscriptions').catch(() => ({ items: [] })),
    api('/api/notifications').catch(() => ({ items: [] })),
    api('/api/rule-subscriptions').catch(() => ({ items: [] })),
  ]);
  const ruleSummary = (r) => [
    r.location || null,
    r.max_price_year != null ? ('≤$' + r.max_price_year + t('perYear')) : null,
    r.max_price_month != null ? ('≤$' + r.max_price_month + t('perMonth')) : null,
    r.min_ram_mb != null ? ('RAM≥' + r.min_ram_mb + 'MB') : null,
    r.min_cpu != null ? ('CPU≥' + r.min_cpu) : null,
    r.keyword ? ('“' + r.keyword + '”') : null,
  ].filter(Boolean).join(' · ') || t('ruleAny');
  view.innerHTML = `<h1>${esc(t('myAccount'))}</h1>
  <div class="form" id="acct-profile" style="margin:0 0 20px;max-width:640px">
    <div id="acctMsg"></div>
    <form id="acctForm">
      <label>${esc(t('username'))}</label><input name="name" value="${esc(state.user.name || '')}" readonly disabled>
      <p class="muted">${esc(t('usernameReadonly'))}</p>
      <label>${esc(t('email'))}</label><input name="current_email" type="email" value="${esc(state.user.email)}" readonly disabled>
      <label>${esc(t('newEmail'))}</label><input name="email" type="email" placeholder="${esc(state.user.email)}">
      <div class="bind-code-row">
        <input name="email_code" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="${esc(t('verificationCode'))}">
        <button class="btn" type="button" id="sendEmailCodeBtn">${esc(t('sendCode'))}</button>
      </div>
      <div id="emailCodeMsg"></div>
      ${state.user.is_admin ? `<p class="muted">${esc(t('adminNoCode'))}</p>` : ''}
      <label>${esc(t('telegram'))} ${esc(t('optional'))}</label><input name="telegram_username" value="${esc(state.user.telegram_username || '')}" placeholder="@username">
      <p class="muted">${esc(t('contactHint'))}</p>
      <button class="btn primary" type="submit">${esc(t('saveAccount'))}</button>
    </form>
  </div>
  <h2 id="acct-subscriptions">${esc(t('mySubscriptions'))}</h2>
  ${subs.items.length ? `<div class="grid">${subs.items.map(cardHtml).join('')}</div>` : `<p class="muted">${esc(t('noSubscriptions'))}</p>`}
  <h2 id="acct-rules" style="margin-top:28px">${esc(t('ruleSubscriptions'))}</h2>
  <p class="muted">${esc(t('ruleHint'))}</p>
  ${rules.items.length ? `<table class="list"><tbody>${rules.items.map(r => `<tr><td>${esc(r.name || ('#' + r.id))}</td><td>${esc(ruleSummary(r))}</td><td><button class="btn" data-del-rule="${r.id}">${esc(t('delete'))}</button></td></tr>`).join('')}</tbody></table>` : `<p class="muted">${esc(t('noRules'))}</p>`}
  <div class="form" style="margin:12px 0 20px;max-width:640px">
    <form id="ruleForm">
      <label>${esc(t('ruleName'))}</label><input name="name" placeholder="LA cheap">
      <label>${esc(t('ruleLocation'))}</label><input name="location" placeholder="Los Angeles">
      <label>${esc(t('ruleMaxYear'))}</label><input name="max_price_year" type="number" step="0.01" min="0">
      <label>${esc(t('ruleMaxMonth'))}</label><input name="max_price_month" type="number" step="0.01" min="0">
      <label>${esc(t('ruleMinRam'))}</label><input name="min_ram_mb" type="number" step="1" min="0">
      <label>${esc(t('ruleMinCpu'))}</label><input name="min_cpu" type="number" step="1" min="0">
      <label>${esc(t('ruleKeyword'))}</label><input name="keyword">
      <button class="btn primary" type="submit" style="margin-top:12px">${esc(t('ruleAdd'))}</button>
      <span id="ruleMsg"></span>
    </form>
  </div>
  <h2 id="acct-notifications" style="margin-top:28px">${esc(t('notifications'))}</h2>
  ${notes.items.length ? `<table class="list"><thead><tr><th>${esc(t('status'))}</th><th>${esc(t('products'))}</th><th>${esc(t('createdAt'))}</th></tr></thead>
  <tbody>${notes.items.map(n => `<tr><td>${esc(t(n.status) || n.status)}</td><td>${esc(n.product_name)}</td><td>${esc((n.created_at || '').replace('T', ' ').slice(0, 19))}</td></tr>`).join('')}</tbody></table>` : `<p class="muted">—</p>`}
  <h2 id="acct-password" style="margin-top:28px">${esc(t('changePassword'))}</h2>
  <div class="form" style="margin:0 0 20px;max-width:640px">
    <form id="passwordForm">
      <label>${esc(t('currentPassword'))}</label>
      <input name="current_password" type="password" autocomplete="current-password">
      <label>${esc(t('newPassword'))}</label>
      <input name="new_password" type="password" autocomplete="new-password">
      <label>${esc(t('confirmPassword'))}</label>
      <input name="confirm_password" type="password" autocomplete="new-password">
      <label>${esc(t('verificationCode'))}</label>
      <div class="bind-code-row">
        <input name="code" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="${esc(t('verificationCode'))}">
        <button class="btn" type="button" id="sendPwCodeBtn">${esc(t('sendCode'))}</button>
      </div>
      <div id="pwCodeMsg"></div>
      ${state.user.is_admin ? `<p class="muted">${esc(t('adminNoCode'))}</p>` : ''}
      <button class="btn primary" type="submit" style="margin-top:16px">${esc(t('save'))}</button>
      <span id="pwMsg"></span>
    </form>
  </div>
  <h2 id="acct-bindings" style="margin-top:28px">${esc(t('bindMethods'))}</h2>
  <div id="bindBox"><p class="muted">${esc(t('loading'))}</p></div>`;
  bindProductButtons(view);
  // Send the email-change code to the new address (5 min, one use).
  document.getElementById('sendEmailCodeBtn').onclick = async () => {
    const msg = document.getElementById('emailCodeMsg');
    const newEmail = String(document.querySelector('#acctForm input[name="email"]').value || '').trim();
    if (!newEmail) { msg.innerHTML = `<div class="error">${esc(t('invalidEmail'))}</div>`; return; }
    try {
      await api('/api/account/email/code', { method: 'POST', body: JSON.stringify({ email: newEmail }) });
      msg.innerHTML = `<div class="success">${esc(t('changeCodeSent').replace('{email}', newEmail))}</div>`;
    } catch (err) {
      msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
    }
  };
  document.getElementById('acctForm').onsubmit = async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const msgEl = document.getElementById('acctMsg');
    // The username is read-only and never sent. A new email is only
    // sent together with the code emailed to that new address.
    const body = { telegram_username: fd.get('telegram_username') };
    const newEmail = String(fd.get('email') || '').trim();
    let emailChanged = false;
    if (newEmail && newEmail.toLowerCase() !== state.user.email.toLowerCase()) {
      const code = String(fd.get('email_code') || '').trim();
      // Regular users need the code emailed to the new address; admins
      // skip the code step (the server decides by is_admin).
      if (!code && !state.user.is_admin) { msgEl.innerHTML = `<div class="error">${esc(t('needChangeCode'))}</div>`; return; }
      body.email = newEmail; body.email_code = code; emailChanged = true;
    }
    try {
      const d = await api('/api/account', { method: 'PUT', body: JSON.stringify(body) });
      state.user = d.user;
      document.getElementById('acctMsg').innerHTML = `<div class="success">${esc(t(emailChanged ? 'emailChanged' : 'accountSaved'))}</div>`;
      renderAuthLinks();
    } catch (err) {
      document.getElementById('acctMsg').innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
    }
  };
  // Change password (same validation + endpoint as the admin settings
  // "account security" form; any logged-in user may change their own).
  // A code emailed to the current address is required on top of the
  // current password — for regular users; admins skip the code step
  // (the server decides by is_admin), but still enter the current
  // password.
  document.getElementById('sendPwCodeBtn').onclick = async () => {
    const msg = document.getElementById('pwCodeMsg');
    try {
      await api('/api/account/password/code', { method: 'POST', body: JSON.stringify({}) });
      msg.innerHTML = `<div class="success">${esc(t('changeCodeSent').replace('{email}', state.user.email))}</div>`;
    } catch (err) {
      msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
    }
  };
  document.getElementById('passwordForm').onsubmit = async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const msg = document.getElementById('pwMsg');
    const current = String(fd.get('current_password') || '');
    const next = String(fd.get('new_password') || '');
    const confirm = String(fd.get('confirm_password') || '');
    const code = String(fd.get('code') || '').trim();
    if (next.length < 8) { msg.innerHTML = `<span class="error">${esc(t('passwordTooShort'))}</span>`; return; }
    if (next !== confirm) { msg.innerHTML = `<span class="error">${esc(t('passwordMismatch'))}</span>`; return; }
    if (!code && !state.user.is_admin) { msg.innerHTML = `<span class="error">${esc(t('needChangeCode'))}</span>`; return; }
    try {
      await api('/api/account/password', { method: 'POST', body: JSON.stringify({ current_password: current, new_password: next, confirm_password: confirm, code }) });
      e.target.reset();
      msg.innerHTML = `<span class="success">${esc(t('passwordChanged'))}</span>`;
    } catch (err) {
      const key = err.code === 'invalid_credentials' ? 'wrongCurrentPassword' : err.code === 'password_too_short' ? 'passwordTooShort' : err.code === 'password_mismatch' ? 'passwordMismatch' : null;
      msg.innerHTML = `<span class="error">${esc(key ? t(key) : errorText(err.code || err.message))}</span>`;
    }
  };
  // Header account menu deep-links: /account?section=subscriptions (etc.)
  // scrolls to that section. Deferred so it runs after route()'s
  // window.scrollTo(0, 0) at the end of the render.
  const section = query ? query.get('section') : '';
  if (section) {
    const ids = { profile: 'acct-profile', subscriptions: 'acct-subscriptions', notifications: 'acct-notifications', password: 'acct-password', bindings: 'acct-bindings' };
    const target = document.getElementById(ids[section] || '');
    if (target) setTimeout(() => target.scrollIntoView({ block: 'start' }), 0);
  }
  renderBindings(document.getElementById('bindBox'));
}

// ---------------- account: link login methods ----------------
// Google / Telegram binding. Both directions (bind and unbind) require a
// 6-digit email code first (5 min TTL, single-use, 5 wrong attempts locks
// that attempt). Google uses the existing GIS button; Telegram uses the
// existing Bot API: the user sends a proof code to the bot.
async function renderBindings(box) {
  if (!box) return;
  let st;
  try {
    st = await api('/api/account/bindings');
  } catch (e) {
    box.innerHTML = `<div class="error">${esc(errorText(e.code || e.message))}</div>`;
    return;
  }
  const cfg = await loadConfig();
  const providerName = (p) => p === 'google' ? 'Google' : 'Telegram';
  const historyRows = (st.recent || []).map(ev =>
    `<tr><td>${esc((ev.created_at || '').replace('T', ' ').slice(0, 19))}</td><td>${esc(providerName(ev.provider))}</td><td>${esc(ev.action === 'bind' ? t('bindAction') : t('unbind'))}</td><td>${esc(ev.result === 'ok' ? t('success') : errorText(ev.result))}</td></tr>`).join('');
  box.innerHTML = `
  <div class="panel bind-panel" style="max-width:640px">
    <h3 style="margin-top:0">Google</h3>
    <p>${st.google.bound
      ? `<b>${esc(t('bound'))}</b> · ${esc(st.google.identifier || '')}`
      : esc(t('notBound'))}</p>
    ${st.google.bound ? `
      <div class="bind-row" data-provider="google" data-action="unbind" hidden>
        <label>${esc(t('verificationCode'))}</label>
        <div class="bind-code-row">
          <input name="code" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="${esc(t('verificationCode'))}">
          <button class="btn" type="button" data-send>${esc(t('sendBindCode'))}</button>
        </div>
        <div class="bind-msg"></div>
        <button class="btn danger" type="button" data-confirm style="margin-top:10px">${esc(t('confirmUnbind'))}</button>
      </div>
      <button class="btn" type="button" data-toggle-unbind>${esc(t('unbind'))}</button>`
    : `
      <div class="bind-row" data-provider="google" data-action="bind">
        <label>${esc(t('verificationCode'))}</label>
        <div class="bind-code-row">
          <input name="code" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="${esc(t('verificationCode'))}">
          <button class="btn" type="button" data-send>${esc(t('sendBindCode'))}</button>
        </div>
        <div class="bind-msg"></div>
        ${cfg.googleClientId ? `<div style="margin-top:12px"><div id="bindGoogleBtn"></div><p class="muted">${esc(t('bindGoogle'))}</p></div>` : ''}
      </div>`}
  </div>
  <div class="panel bind-panel" style="max-width:640px">
    <h3 style="margin-top:0">Telegram</h3>
    <p>${st.telegram.bound
      ? `<b>${esc(t('bound'))}</b> · ${esc(st.telegram.identifier || '')}`
      : esc(t('notBound'))}</p>
    ${st.telegram.bound ? `
      <div class="bind-row" data-provider="telegram" data-action="unbind" hidden>
        <label>${esc(t('verificationCode'))}</label>
        <div class="bind-code-row">
          <input name="code" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="${esc(t('verificationCode'))}">
          <button class="btn" type="button" data-send>${esc(t('sendBindCode'))}</button>
        </div>
        <div class="bind-msg"></div>
        <button class="btn danger" type="button" data-confirm style="margin-top:10px">${esc(t('confirmUnbind'))}</button>
      </div>
      <button class="btn" type="button" data-toggle-unbind>${esc(t('unbind'))}</button>`
    : `
      <div class="bind-row" data-provider="telegram" data-action="bind">
        <label>${esc(t('verificationCode'))}</label>
        <div class="bind-code-row">
          <input name="code" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="${esc(t('verificationCode'))}">
          <button class="btn" type="button" data-send>${esc(t('sendBindCode'))}</button>
        </div>
        <div class="bind-msg"></div>
        <button class="btn" type="button" data-tg-start style="margin-top:10px">${esc(t('getTgCode'))}</button>
        <div class="tg-proof" hidden>
          <p class="bind-hint"></p>
          <button class="btn primary" type="button" data-tg-confirm>${esc(t('confirmBind'))}</button>
        </div>
      </div>`}
  </div>
  ${historyRows ? `<h3>${esc(t('bindHistory'))}</h3>
  <table class="list"><thead><tr><th>${esc(t('createdAt'))}</th><th>${esc(t('account'))}</th><th>${esc(t('actions'))}</th><th>${esc(t('status'))}</th></tr></thead>
  <tbody>${historyRows}</tbody></table>` : ''}`;
  const showMsg = (row, html) => { row.querySelector('.bind-msg').innerHTML = html; };
  const reload = () => renderBindings(box);
  box.querySelectorAll('[data-toggle-unbind]').forEach(btn => {
    btn.onclick = () => {
      const row = btn.parentElement.querySelector('.bind-row');
      row.hidden = false;
      btn.hidden = true;
    };
  });
  // Send the email code for a bind/unbind step.
  box.querySelectorAll('[data-send]').forEach(btn => {
    btn.onclick = async () => {
      const row = btn.closest('.bind-row');
      const { provider, action } = row.dataset;
      btn.disabled = true;
      try {
        await api('/api/account/bind/code', { method: 'POST', body: JSON.stringify({ provider, action }) });
        showMsg(row, `<div class="success">${esc(t('bindCodeSent').replace('{email}', st.email))}</div>`);
      } catch (e) {
        showMsg(row, `<div class="error">${esc(errorText(e.code || e.message))}</div>`);
      } finally { btn.disabled = false; }
    };
  });
  // Unbind confirmation (both providers share this path).
  box.querySelectorAll('[data-confirm]').forEach(btn => {
    btn.onclick = async () => {
      const row = btn.closest('.bind-row');
      const { provider } = row.dataset;
      const code = row.querySelector('input[name="code"]').value.trim();
      if (!code) { showMsg(row, `<div class="error">${esc(t('needBindCode'))}</div>`); return; }
      btn.disabled = true;
      try {
        await api('/api/account/unbind/' + provider, { method: 'POST', body: JSON.stringify({ code }) });
        showMsg(row, `<div class="success">${esc(t('unbindSuccess'))}</div>`);
        setTimeout(reload, 600);
      } catch (e) {
        showMsg(row, `<div class="error">${esc(errorText(e.code || e.message))}</div>`);
      } finally { btn.disabled = false; }
    };
  });
  // Google bind: the GIS button supplies the credential; the email code
  // entered above is checked first on the server.
  const googleRow = box.querySelector('.bind-row[data-provider="google"][data-action="bind"]');
  if (googleRow && cfg.googleClientId) {
    await renderGoogleButton('bindGoogleBtn', cfg.googleClientId, async (credential) => {
      const code = googleRow.querySelector('input[name="code"]').value.trim();
      if (!code) { showMsg(googleRow, `<div class="error">${esc(t('needBindCode'))}</div>`); return; }
      try {
        await api('/api/account/bind/google', { method: 'POST', body: JSON.stringify({ credential, code }) });
        showMsg(googleRow, `<div class="success">${esc(t('bindSuccess'))}</div>`);
        setTimeout(reload, 600);
      } catch (e) {
        showMsg(googleRow, `<div class="error">${esc(errorText(e.code || e.message))}</div>`);
      }
    });
  }
  // Telegram bind: email code -> proof code from the bot -> confirm.
  const tgRow = box.querySelector('.bind-row[data-provider="telegram"][data-action="bind"]');
  if (tgRow) {
    let tgCode = '';
    tgRow.querySelector('[data-tg-start]').onclick = async () => {
      const code = tgRow.querySelector('input[name="code"]').value.trim();
      if (!code) { showMsg(tgRow, `<div class="error">${esc(t('needBindCode'))}</div>`); return; }
      const btn = tgRow.querySelector('[data-tg-start]');
      btn.disabled = true;
      try {
        const d = await api('/api/account/bind/telegram/start', { method: 'POST', body: JSON.stringify({ code }) });
        tgCode = d.tg_code;
        const proof = tgRow.querySelector('.tg-proof');
        proof.hidden = false;
        proof.querySelector('.bind-hint').textContent =
          t('tgBindHint').replace('{bot}', d.bot_username ? '@' + d.bot_username : 'Bot').replace('{code}', tgCode);
        showMsg(tgRow, '');
      } catch (e) {
        showMsg(tgRow, `<div class="error">${esc(errorText(e.code || e.message))}</div>`);
      } finally { btn.disabled = false; }
    };
    tgRow.querySelector('[data-tg-confirm]').onclick = async () => {
      if (!tgCode) return;
      const btn = tgRow.querySelector('[data-tg-confirm]');
      btn.disabled = true;
      try {
        await api('/api/account/bind/telegram/confirm', { method: 'POST', body: JSON.stringify({ tg_code: tgCode }) });
        showMsg(tgRow, `<div class="success">${esc(t('bindSuccess'))}</div>`);
        setTimeout(reload, 600);
      } catch (e) {
        showMsg(tgRow, `<div class="error">${esc(errorText(e.code || e.message))}</div>`);
      } finally { btn.disabled = false; }
    };
  }
}

// ---------------- admin ----------------
function adminTabs(view, tab) {
  const tabs = [['dashboard', '仪表盘'], ['scrape', 'adminScrape'], ['providers', 'adminProviders'], ['tags', 'tagLibrary'], ['navigation', 'navSettings'], ['rules', 'scrapeRules'], ['library', '适配器库'], ['jobs', 'adminJobs'], ['users', 'userManagement'], ['subscriptions', '订阅管理'], ['messages', 'adminMessages'], ['exits', '出口管理'], ['settings', 'adminSettings']];
  const visibleTabs = tabs.filter(([k]) => k !== 'rules' || (state.config && state.config.showRulesMenu));
  return `<nav class="admin-sidebar">${visibleTabs.map(([k, label]) =>
    `<button data-tab="${k}" class="${tab === k ? 'active' : ''}">${esc(t(label))}${k === 'messages' && state.adminUnreadMessages > 0 ? `<span class="admin-unread-badge">${state.adminUnreadMessages > 99 ? '99+' : state.adminUnreadMessages}</span>` : ''}</button>`).join('')}</nav>`;
}
async function renderAdmin(view, tab, query) {
  if (!state.user) {
    view.innerHTML = `<div class="notice">${esc(t('loginRequired'))}</div><p><a class="btn primary" href="/login">${esc(t('goLogin'))}</a></p>`;
    return;
  }
  if (!state.user.is_admin) {
    view.innerHTML = `<div class="error">${esc(t('adminRequired'))}</div>`;
    return;
  }
  // 旧版独立“产品管理”页已并入商家子菜单：直接回到商家管理。
  if (tab === 'products') { navigate('/admin?tab=providers'); return; }
  // 旧版独立“横幅设置”页已并入系统设置（站点设置）：直接跳过去。
  if (tab === 'banner') { navigate('/admin?tab=settings'); return; }
  // 旧版独立“导航设置”页已并入系统设置（导航子页）：直接跳过去。
  // “标签库”已重新提为后台主菜单（与系统设置平级），不再重定向。
  // 旧版独立“站点统计”页已并入系统设置：直接跳过去。
  if (tab === 'stats') { navigate('/admin?tab=settings&sub=stats'); return; }
  try {
    const d = await api('/api/admin/messages/unread');
    state.adminUnreadMessages = Number(d.unread || 0);
  } catch { /* badge is best-effort */ }
  view.innerHTML = `<h1>${esc(t('admin'))}</h1><div class="admin-layout">${adminTabs(view, tab)}<div class="admin-content" id="adminBody"><p>${esc(t('loading'))}</p></div></div>`;
  view.querySelectorAll('[data-tab]').forEach(b => {
    b.onclick = () => { navigate('/admin?tab=' + b.dataset.tab); };
  });
  const body = document.getElementById('adminBody');
  try {
    if (tab === 'dashboard') await renderAdminDashboard(body);
    else if (tab === 'subscriptions') await renderAdminSubscriptions(body);
    else if (tab === 'messages') await renderAdminMessages(body);
    else if (tab === 'exits') await renderAdminExits(body);
    else if (tab === 'scrape') await renderAdminScrape(body);
    else if (tab === 'rules') await renderAdminScrapeRules(body);
    else if (tab === 'library') await renderAdminScrapeLibrary(body);
    else if (tab === 'providers') {
      const providerId = query ? Number(query.get('provider') || 0) : 0;
      if (providerId && query && query.get('scrapeConfig')) await renderAdminProviderScrapeConfig(body, providerId);
      else if (providerId) await renderAdminProviderProducts(body, providerId);
      else await renderAdminProviders(body);
    }
    else if (tab === 'navigation') await renderSettingsNavigation(body);
    else if (tab === 'settings') await renderAdminSettings(body, query ? query.get('sub') : null);
    else if (tab === 'tags') await renderSettingsTagLibrary(body);
    else if (tab === 'jobs') await renderAdminJobs(body);
    else if (tab === 'users') await renderAdminUsers(body);
  } catch (e) {
    body.innerHTML = `<div class="error">${esc(e.code || e.message)}</div>`;
  }
}

function kindLabel(kind) {
  return t('kind' + kind.charAt(0).toUpperCase() + kind.slice(1).replace(/_([a-z])/g, (_, c) => c.toUpperCase())) || kind;
}

// Shared rendering of a scrape/test-scrape result: per-rule counts,
// live vs history split, product table, per-page four-spec checks and
// the weak-signal review list. `showApply` adds the save-to-catalog
// button (scrape page only; test scrape never imports).
function scrapeResultHtml(d, showApply) {
  const live = (d.products || []).filter(p => p.source !== 'archive');
  const hist = (d.products || []).filter(p => p.source === 'archive');
  let h = `<h3>${esc(t('scrapePreview'))}: ${esc(d.provider.name)} — ${d.products.length} ${esc(t('productsFound'))}</h3>
  ${d.single ? `<p class="muted">${esc(t('scrapeSingleBadge'))}</p>` : ''}
  <p class="muted">${esc(d.provider.description || '')} · ${esc(d.provider.website || '')}</p>
  <p>${esc(t('liveCount'))}: ${live.length} · ${esc(t('historyCount'))}: ${hist.length}${d.archive_status ? ' · ' + esc(t('archiveStatus')) + ': ' + esc(d.archive_status) : ''}</p>`;
  if ((d.rule_results || []).length) {
    h += `<h4>${esc(t('ruleResults'))}</h4>
    <div class="table-scroll"><table class="admin"><thead><tr><th>${esc(t('ruleName'))}</th><th>${esc(t('ruleKind'))}</th><th>${esc(t('ruleFound'))}</th><th>${esc(t('ruleApplied'))}</th><th>${esc(t('ruleSkipped'))}</th></tr></thead><tbody>
    ${d.rule_results.map(r => `<tr><td>${esc(r.name)}</td><td>${esc(kindLabel(r.kind))}</td><td>${r.found}</td><td>${r.applied ? '✓' : '—'}</td><td>${r.skipped ? '✓' : '—'}</td></tr>`).join('')}
    </tbody></table></div>`;
  }
  if (!d.products.length) {
    h += `<div class="notice">${esc(t('noProductsFound'))}</div>`;
  } else {
    h += `<div class="table-scroll"><table class="admin"><thead><tr>
        <th>${esc(t('products'))}</th><th>${esc(t('cpu'))}</th><th>${esc(t('ram'))}</th><th>${esc(t('storage'))}</th>
        <th>${esc(t('traffic'))}</th><th>${esc(t('price'))}</th><th>${esc(t('stock'))}</th><th>${esc(t('locations'))}</th>
      </tr></thead><tbody>${d.products.map(p => `<tr>
        <td>${esc(p.name)}</td><td>${p.cpu ?? '—'}</td><td>${fmtRam(p.ram_mb)}</td><td>${fmtGB(p.storage_gb)}</td>
        <td>${p.traffic_unlimited ? t('unlimited') : fmtGB(p.traffic_gb)}</td>
        <td>${p.price_month != null ? '$' + p.price_month + t('perMonth') : ''} ${p.price_year != null ? '$' + p.price_year + t('perYear') : ''}</td>
        <td>${esc(p.stock)}${p.source === 'archive' && p.snapshot_date ? ' · ' + esc(t('archiveSnapshot').replace('{d}', p.snapshot_date)) : ''}</td><td>${esc(locSummary(p.locations))}</td>
      </tr>`).join('')}</tbody></table></div>
      <p class="muted">${esc(d.note || '')}</p>`;
  }
  if ((d.page_checks || []).length) {
    h += `<h4>${esc(t('pageChecks'))}</h4>
    <div class="table-scroll"><table class="admin"><thead><tr><th>${esc(t('website'))}</th><th>CPU</th><th>${esc(t('ram'))}</th><th>${esc(t('storage'))}</th><th>IP</th><th>${esc(t('pageCheckIsProduct'))}</th><th>${esc(t('pageCheckProducts'))}</th></tr></thead><tbody>
    ${d.page_checks.map(c => `<tr><td style="max-width:320px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(c.url)}</td><td>${c.cpu ? '✓' : '—'}</td><td>${c.ram ? '✓' : '—'}</td><td>${c.disk ? '✓' : '—'}</td><td>${c.ip ? '✓' : '—'}</td><td>${c.is_product ? '✓' : '—'}</td><td>${c.products}</td></tr>`).join('')}
    </tbody></table></div>`;
  }
  if ((d.review || []).length) {
    h += `<h4>${esc(t('reviewList'))}</h4>
    <div class="table-scroll"><table class="admin"><thead><tr><th>${esc(t('products'))}</th><th>${esc(t('reviewMissing'))}</th><th>${esc(t('reviewSnippet'))}</th></tr></thead><tbody>
    ${d.review.map(r => `<tr><td>${esc(r.name || r.url)}</td><td>${esc((r.missing || []).join(', '))}</td><td>${esc(r.snippet || '')}</td></tr>`).join('')}
    </tbody></table></div>`;
  }
  if (showApply && d.products.length) {
    h += `<button class="btn primary" id="applyScrape">${esc(t('applyScrape'))}</button>
      <span id="applyMsg"></span>`;
  }
  return h;
}


async function renderAdminDashboard(body) {
  const [stats, events, msgUnread] = await Promise.all([
    api('/api/stats').catch(() => ({})),
    api('/api/stock-events').catch(() => null),
    api('/api/admin/messages/unread').catch(() => null),
  ]);
  if (msgUnread) state.adminUnreadMessages = Number(msgUnread.unread || 0);
  const evList = events ? (events.items || events.events || []) : null;
  let todayEvents = '—';
  if (evList) {
    const today = new Date(); today.setHours(0, 0, 0, 0);
    todayEvents = evList.filter(e => {
      const d = new Date(String(e.created_at || '').replace(' ', 'T') + (/Z$/.test(e.created_at || '') ? '' : 'Z'));
      return !isNaN(d) && d >= today;
    }).length;
  }
  body.innerHTML = `<div class="stats stats-5">
      ${statCardHtml(stats.providers, '商家')}
      ${statCardHtml(stats.totalProducts, '产品')}
      ${statCardHtml(stats.inStock, '现货')}
      ${statCardHtml(stats.subscriptions, '订阅')}
      ${statCardHtml(todayEvents, '今日事件')}
    </div>
    <div class="panel"><h3>快捷入口</h3>
      <div class="quick-entries">
        <a class="btn primary" href="/admin?tab=scrape">${esc(t('adminScrape'))}</a>
        <a class="btn" href="/admin?tab=providers">${esc(t('adminProviders'))}</a>
        <a class="btn" href="/admin?tab=jobs">${esc(t('adminJobs'))}</a>
        <a class="btn" href="/admin?tab=users">${esc(t('userManagement'))}</a>
        <a class="btn" href="/admin?tab=subscriptions">订阅管理</a>
        <a class="btn" href="/admin?tab=messages">${esc(t('adminMessages'))}${state.adminUnreadMessages > 0 ? ` (${state.adminUnreadMessages})` : ''}</a>
        <a class="btn" href="/admin?tab=settings">${esc(t('adminSettings'))}</a>
        <a class="btn" href="/">查看前台</a>
      </div>
    </div>
    ${state.adminUnreadMessages > 0 ? `<div class="notice admin-message-reminder"><span>${esc(t('unreadMessages'))}: <b>${state.adminUnreadMessages}</b></span><a class="btn small primary" href="/admin?tab=messages">${esc(t('adminMessages'))}</a></div>` : ''}
    ${evList ? stockEventsHtml(evList, { limit: 20, more: false }) : `<div class="panel"><h3>实时优惠</h3><p class="muted">事件接口暂不可用（/api/stock-events），后端上线后这里会显示最近动态。</p></div>`}`;
}

async function renderAdminExits(body) {
  const d = await api('/api/admin/exits');
  const items = d.items || [];
  const statusHtml = (e) => {
    if (!e.last_checked_at) return '<span class="muted">未检测</span>';
    if (e.last_status === 'ok') return `<span class="badge in">正常</span> ${esc(e.last_ip || '')} · ${e.last_latency_ms || 0}ms`;
    return `<span class="badge out">失败</span> <span class="muted">${esc(e.last_error || '')}</span>`;
  };
  body.innerHTML = `<div class="panel">
      <h3>出口管理</h3>
      <p class="muted">抓取与库存探针的出口。商家站被 Cloudflare 拦截（如 DMIT 的 cart.php?a=add&amp;pid= 链接）时自动换下一条出口重试。支持 http://、https://、socks5://（可带账号密码，密码保存后只显示 ****）。</p>
      <div class="row">
        <div><label>使用出口</label>
          <select id="exitEnabled"><option value="1" ${d.enabled ? 'selected' : ''}>启用</option><option value="0" ${d.enabled ? '' : 'selected'}>停用（全部直连）</option></select></div>
        <div><label>策略</label>
          <select id="exitStrategy">
            <option value="direct_first" ${d.strategy !== 'proxy_first' ? 'selected' : ''}>直连优先，被拦换出口</option>
            <option value="proxy_first" ${d.strategy === 'proxy_first' ? 'selected' : ''}>出口优先轮换，直连兜底</option>
          </select></div>
      </div>
      <div class="form-actions"><span id="exitSettingsMsg"></span>
        <button class="btn" id="exitCheckAll">全部检测</button>
        <button class="btn primary" id="exitSettingsSave">${esc(t('save'))}</button></div>
    </div>
    <div class="panel">
      <h3>出口列表</h3>
      <div id="exitRows">${items.map(e => `<div class="exit-row" data-exit="${e.id}">
          <input data-f="name" value="${esc(e.name || '')}" placeholder="备注（如 香港）" aria-label="备注">
          <input data-f="url" value="${esc(e.url || '')}" placeholder="socks5://host:1080" aria-label="出口地址">
          <label class="promo-enabled"><input data-f="enabled" type="checkbox" ${e.enabled ? 'checked' : ''}> 启用</label>
          <span class="exit-status">${statusHtml(e)}${e.last_checked_at ? `<br><span class="muted">${esc(String(e.last_checked_at).replace('T', ' '))}</span>` : ''}</span>
          <button class="btn small" data-exit-check="${e.id}">检测</button>
          <button class="btn small primary" data-exit-save="${e.id}">${esc(t('save'))}</button>
          <button class="btn small danger" data-exit-del="${e.id}">${esc(t('delete'))}</button>
        </div>`).join('') || '<p class="muted">暂无出口，添加后被 Cloudflare 拦截的商家（如 DMIT）会自动换出口抓取。</p>'}</div>
      <div class="exit-row exit-add">
        <input id="newExitName" placeholder="备注（如 香港）" aria-label="备注">
        <input id="newExitUrl" placeholder="socks5://host:1080 或 http://host:8080" aria-label="出口地址">
        <span></span><span></span>
        <button class="btn primary" id="addExitBtn">${esc(t('add'))}出口</button>
      </div>
      <p class="muted" id="exitMsg"></p>
    </div>
    <div class="panel" id="cookiePanel"><h3>商家 Cookie 续期</h3><p class="muted">加载中…</p></div>
    <div class="panel" id="browserPanel"><h3>商家浏览器会话</h3><p class="muted">加载中…</p></div>`;
  renderAdminCookies(items);
  renderAdminBrowserSessions(items);
  const msg = (text, isErr) => {
    const el = document.getElementById('exitMsg');
    if (el) { el.textContent = text; el.style.color = isErr ? 'var(--danger, #d33)' : ''; }
  };
  document.getElementById('exitSettingsSave').onclick = async () => {
    try {
      await api('/api/admin/exits/settings', { method: 'PUT', body: JSON.stringify({
        enabled: document.getElementById('exitEnabled').value === '1',
        strategy: document.getElementById('exitStrategy').value,
      }) });
      msg('已保存');
    } catch (e) { msg(e.code || e.message, true); }
  };
  document.getElementById('exitCheckAll').onclick = async (ev) => {
    ev.target.disabled = true; msg('检测中…');
    try { await api('/api/admin/exits/check-all', { method: 'POST' }); await renderAdminExits(body); }
    catch (e) { msg(e.code || e.message, true); ev.target.disabled = false; }
  };
  document.getElementById('addExitBtn').onclick = async () => {
    const url = document.getElementById('newExitUrl').value.trim();
    if (!url) { msg('请填出口地址', true); return; }
    try {
      await api('/api/admin/exits', { method: 'POST', body: JSON.stringify({
        name: document.getElementById('newExitName').value.trim(), url, enabled: true,
      }) });
      await renderAdminExits(body);
    } catch (e) { msg(e.code === 'invalid_exit_url' ? '出口地址格式不对（需 http/https/socks5）' : (e.code || e.message), true); }
  };
  body.querySelectorAll('[data-exit-save]').forEach(btn => {
    btn.onclick = async () => {
      const row = btn.closest('[data-exit]');
      const get = (f) => row.querySelector(`[data-f="${f}"]`);
      try {
        await api('/api/admin/exits/' + btn.dataset.exitSave, { method: 'PUT', body: JSON.stringify({
          name: get('name').value.trim(), url: get('url').value.trim(), enabled: !!get('enabled').checked,
        }) });
        msg('已保存');
      } catch (e) { msg(e.code === 'invalid_exit_url' ? '出口地址格式不对' : (e.code || e.message), true); }
    };
  });
  body.querySelectorAll('[data-exit-check]').forEach(btn => {
    btn.onclick = async () => {
      btn.disabled = true; msg('检测中…');
      try { await api(`/api/admin/exits/${btn.dataset.exitCheck}/check`, { method: 'POST' }); await renderAdminExits(body); }
      catch (e) { msg(e.code || e.message, true); btn.disabled = false; }
    };
  });
  body.querySelectorAll('[data-exit-del]').forEach(btn => {
    btn.onclick = async () => {
      if (!confirm(t('confirmDelete'))) return;
      await api('/api/admin/exits/' + btn.dataset.exitDel, { method: 'DELETE' });
      await renderAdminExits(body);
    };
  });
}

async function renderAdminCookies(exits) {
  const panel = document.getElementById('cookiePanel');
  if (!panel) return;
  let items = [];
  try { items = (await api('/api/admin/cookies')).items || []; } catch (e) { /* older backend */ }
  const exitOpts = (sel) => `<option value="0" ${!sel ? 'selected' : ''}>直连</option>` +
    (exits || []).map(e => `<option value="${e.id}" ${sel === e.id ? 'selected' : ''}>${esc(e.name || e.url)}</option>`).join('');
  const status = (c) => !c.last_refreshed_at ? '<span class="muted">未刷新</span>'
    : c.last_status === 'ok' ? `<span class="badge in">正常</span> <span class="muted">${esc(c.last_refreshed_at)}</span>`
    : `<span class="badge out">${c.last_status === 'challenge' ? '被挑战页拦截' : '失败'}</span> <span class="muted">${esc(c.last_error || '')}</span>`;
  panel.innerHTML = `<h3>商家 Cookie 续期</h3>
    <p class="muted">按商家域名配置出口、刷新网址和间隔（默认每天）：定时经该出口访问刷新网址续期 cookie，库存探针带 cookie 抓取。cookie 绑定出口 IP 与 UA；如商家有 Cloudflare 挑战，先用该出口正常浏览器访问一次，再把 cookie 粘贴进来（只显示名称，不回显值）。</p>
    ${items.map(c => `<div class="exit-row" data-cookie="${c.id}">
      <input data-f="host" value="${esc(c.host)}" aria-label="域名">
      <input data-f="refresh_url" value="${esc(c.refresh_url)}" aria-label="刷新网址">
      <select data-f="exit_id" aria-label="出口">${exitOpts(c.exit_id)}</select>
      <input data-f="interval_hours" type="number" min="1" value="${c.interval_hours || 24}" aria-label="间隔小时" title="间隔（小时）">
      <input data-f="cookie" placeholder="${c.has_cookie ? '已存：' + esc(c.cookie_names) + '（留空不改）' : '粘贴 Cookie'}" aria-label="Cookie">
      <label class="promo-enabled"><input data-f="enabled" type="checkbox" ${c.enabled ? 'checked' : ''}> 启用</label>
      <span class="exit-status">${status(c)}</span>
      <button class="btn small" data-cookie-refresh="${c.id}">立即刷新</button>
      <button class="btn small primary" data-cookie-save="${c.id}">${esc(t('save'))}</button>
      <button class="btn small danger" data-cookie-del="${c.id}">${esc(t('delete'))}</button>
    </div>`).join('') || '<p class="muted">暂无配置。</p>'}
    <div class="exit-row exit-add">
      <input id="newCookieHost" placeholder="域名（如 dmit.io）">
      <input id="newCookieUrl" placeholder="刷新网址（如 https://www.dmit.io/）">
      <select id="newCookieExit">${exitOpts(0)}</select>
      <input id="newCookieHours" type="number" min="1" value="24" title="间隔（小时）">
      <input id="newCookieVal" placeholder="粘贴 Cookie（可空）">
      <span></span><span></span>
      <button class="btn primary" id="addCookieBtn">${esc(t('add'))}配置</button>
    </div>
    <p class="muted" id="cookieMsg"></p>`;
  const msg = (text, isErr) => { const el = document.getElementById('cookieMsg'); if (el) { el.textContent = text; el.style.color = isErr ? 'var(--danger, #d33)' : ''; } };
  document.getElementById('addCookieBtn').onclick = async () => {
    try {
      await api('/api/admin/cookies', { method: 'POST', body: JSON.stringify({
        host: document.getElementById('newCookieHost').value.trim(),
        refresh_url: document.getElementById('newCookieUrl').value.trim(),
        exit_id: Number(document.getElementById('newCookieExit').value),
        interval_hours: Number(document.getElementById('newCookieHours').value) || 24,
        cookie: document.getElementById('newCookieVal').value.trim(), enabled: true,
      }) });
      await renderAdminCookies(exits);
    } catch (e) { msg(e.code || e.message, true); }
  };
  panel.querySelectorAll('[data-cookie-save]').forEach(btn => btn.onclick = async () => {
    const row = btn.closest('[data-cookie]');
    const get = (f) => row.querySelector(`[data-f="${f}"]`);
    try {
      await api('/api/admin/cookies/' + btn.dataset.cookieSave, { method: 'PUT', body: JSON.stringify({
        host: get('host').value.trim(), refresh_url: get('refresh_url').value.trim(),
        exit_id: Number(get('exit_id').value), interval_hours: Number(get('interval_hours').value) || 24,
        cookie: get('cookie').value.trim(), enabled: !!get('enabled').checked,
      }) });
      msg('已保存');
    } catch (e) { msg(e.code || e.message, true); }
  });
  panel.querySelectorAll('[data-cookie-refresh]').forEach(btn => btn.onclick = async () => {
    btn.disabled = true; msg('刷新中…');
    try { await api(`/api/admin/cookies/${btn.dataset.cookieRefresh}/refresh`, { method: 'POST' }); await renderAdminCookies(exits); }
    catch (e) { msg(e.code || e.message, true); btn.disabled = false; }
  });
  panel.querySelectorAll('[data-cookie-del]').forEach(btn => btn.onclick = async () => {
    if (!confirm(t('confirmDelete'))) return;
    await api('/api/admin/cookies/' + btn.dataset.cookieDel, { method: 'DELETE' });
    await renderAdminCookies(exits);
  });
}


async function renderAdminBrowserSessions(exits) {
  const panel = document.getElementById('browserPanel');
  if (!panel) return;
  let items = [];
  try { items = (await api('/api/admin/browser-sessions')).items || []; } catch (e) { /* older backend */ }
  // Keep the currently selected exit as an option even if the exits
  // list failed to load; otherwise saving silently resets it to 直连.
  const exitOpts = (sel) => `<option value="0" ${!sel ? 'selected' : ''}>直连</option>` +
    (sel && !(exits || []).some(e => e.id === sel) ? `<option value="${sel}" selected>出口 #${sel}</option>` : '') +
    (exits || []).map(e => `<option value="${e.id}" ${sel === e.id ? 'selected' : ''}>${esc(e.name || e.url)}</option>`).join('');
  const status = (c) => c.last_status === 'ok' ? `<span class="badge in">正常</span> <span class="muted">库存 ${esc(c.last_stock || '-')} · ${esc(c.last_probed_at || '')}</span>`
    : c.last_status === 'need_verify' ? `<span class="badge out">需手动验证</span> <span class="muted">${esc(c.last_error || '')}</span>`
    : c.last_status === 'need_login' ? `<span class="badge out">需登录</span> <span class="muted">${esc(c.last_error || '')}</span>`
    : c.last_status ? `<span class="badge out">失败</span> <span class="muted">${esc(c.last_error || '')}</span>`
    : '<span class="muted">未探针</span>';
  panel.innerHTML = `<h3>商家浏览器会话</h3>
    <p class="muted">抓取/探针被 Cloudflare 人机验证拦截时自动走这里（同域名只建一个会话，新域名自动创建）。点「验证窗口」手动过一次人机验证即可，不需要商家账号密码；验证后点「结束验证」，cf_clearance 保存在持久目录里，后续探针自动通过。仅页面本身要求账号时才需在窗口里登录。过期会自动提醒站长重新验证。</p>
    ${items.map(c => `<div class="exit-row" data-browser="${c.id}">
      <input data-f="host" value="${esc(c.host)}" aria-label="域名">
      <input data-f="login_url" value="${esc(c.login_url)}" aria-label="登录网址">
      <input data-f="probe_url" value="${esc(c.probe_url)}" aria-label="探针网址">
      <select data-f="exit_id" aria-label="出口">${exitOpts(c.exit_id)}</select>
      <label class="promo-enabled"><input data-f="enabled" type="checkbox" ${c.enabled ? 'checked' : ''}> 启用</label>
      <span class="exit-status">${status(c)}${c.login_running ? ' <span class="badge in">验证窗口开着</span>' : ''}</span>
      <button class="btn small" data-browser-login="${c.id}">验证窗口</button>
      <button class="btn small" data-browser-stop="${c.id}">结束验证</button>
      <button class="btn small" data-browser-probe="${c.id}">测试探针</button>
      <button class="btn small primary" data-browser-save="${c.id}">${esc(t('save'))}</button>
      <button class="btn small danger" data-browser-del="${c.id}">${esc(t('delete'))}</button>
    </div>`).join('') || '<p class="muted">暂无配置。抓取被 Cloudflare 拦截时会自动按域名创建；也可手动添加，例：域名 dmit.io，验证网址 https://www.dmit.io/cart.php?a=add&amp;pid=186，探针同址，出口选香港。</p>'}
    <div class="exit-row exit-add">
      <input id="newBrowserHost" placeholder="域名（如 dmit.io）">
      <input id="newBrowserLogin" placeholder="验证网址">
      <input id="newBrowserProbe" placeholder="探针网址（购物车链接）">
      <select id="newBrowserExit">${exitOpts(0)}</select>
      <span></span><span></span>
      <button class="btn primary" id="addBrowserBtn">${esc(t('add'))}会话</button>
    </div>
    <p class="muted" id="browserMsg"></p>`;
  const msg = (text, isErr) => { const el = document.getElementById('browserMsg'); if (el) { el.textContent = text; el.style.color = isErr ? 'var(--danger, #d33)' : ''; } };
  document.getElementById('addBrowserBtn').onclick = async () => {
    try {
      await api('/api/admin/browser-sessions', { method: 'POST', body: JSON.stringify({
        host: document.getElementById('newBrowserHost').value.trim(),
        login_url: document.getElementById('newBrowserLogin').value.trim(),
        probe_url: document.getElementById('newBrowserProbe').value.trim(),
        exit_id: Number(document.getElementById('newBrowserExit').value),
      }) });
      await renderAdminBrowserSessions(exits);
    } catch (e) { msg(e.code || e.message, true); }
  };
  panel.querySelectorAll('[data-browser-save]').forEach(btn => btn.onclick = async () => {
    const row = btn.closest('[data-browser]'); const get = (f) => row.querySelector(`[data-f="${f}"]`);
    try {
      await api('/api/admin/browser-sessions/' + btn.dataset.browserSave, { method: 'PUT', body: JSON.stringify({
        host: get('host').value.trim(), login_url: get('login_url').value.trim(),
        probe_url: get('probe_url').value.trim(), exit_id: Number(get('exit_id').value),
        enabled: !!get('enabled').checked,
      }) });
      msg('已保存');
    } catch (e) { msg(e.code || e.message, true); }
  });
  panel.querySelectorAll('[data-browser-login]').forEach(btn => btn.onclick = async () => {
    btn.disabled = true; msg('启动验证窗口…');
    try {
      const d = await api(`/api/admin/browser-sessions/${btn.dataset.browserLogin}/login-start`, { method: 'POST' });
      window.open(d.vnc_path, '_blank');
      msg('验证窗口已开：手动过人机验证后回来点「结束验证」');
      await renderAdminBrowserSessions(exits);
    } catch (e) { msg(e.code || e.message, true); btn.disabled = false; }
  });
  panel.querySelectorAll('[data-browser-stop]').forEach(btn => btn.onclick = async () => {
    btn.disabled = true;
    try { await api(`/api/admin/browser-sessions/${btn.dataset.browserStop}/login-stop`, { method: 'POST' }); await renderAdminBrowserSessions(exits); }
    catch (e) { msg(e.code || e.message, true); btn.disabled = false; }
  });
  panel.querySelectorAll('[data-browser-probe]').forEach(btn => btn.onclick = async () => {
    btn.disabled = true; msg('浏览器探针中（约30秒）…');
    try { await api(`/api/admin/browser-sessions/${btn.dataset.browserProbe}/probe`, { method: 'POST' }); await renderAdminBrowserSessions(exits); }
    catch (e) { msg(e.code || e.message, true); btn.disabled = false; }
  });
  panel.querySelectorAll('[data-browser-del]').forEach(btn => btn.onclick = async () => {
    if (!confirm(t('confirmDelete'))) return;
    await api('/api/admin/browser-sessions/' + btn.dataset.browserDel, { method: 'DELETE' });
    await renderAdminBrowserSessions(exits);
  });
}

async function renderAdminMessages(body) {
  const d = await api('/api/admin/messages?limit=200');
  const items = d.items || [];
  state.adminUnreadMessages = Number(d.unread || 0);
  const fmtTime = (s) => esc(String(s || '').replace('T', ' ').replace(/Z$/, ' UTC'));
  body.innerHTML = `<div class="panel">
      <div class="admin-messages-head">
        <h3>${esc(t('adminMessages'))}${state.adminUnreadMessages > 0 ? ` · ${esc(t('unreadMessages'))} ${state.adminUnreadMessages}` : ''}</h3>
        ${state.adminUnreadMessages > 0 ? `<button class="btn small" id="msgReadAll">${esc(t('markAllRead'))}</button>` : ''}
      </div>
      ${items.length ? `<div class="admin-message-list">${items.map(m => `
        <article class="admin-message${m.is_read ? '' : ' unread'}">
          <div class="admin-message-meta">
            <b>${esc(m.nickname)}</b>
            <span>${esc(m.contact)}</span>
            <span class="muted">${fmtTime(m.created_at)}</span>
            <span class="badge ${m.is_read ? 'unknown' : 'in'}">${esc(t(m.is_read ? 'messageRead' : 'messageUnread'))}</span>
          </div>
          <p class="admin-message-content">${esc(m.content)}</p>
          <div class="admin-message-actions">
            <button class="btn small" data-msg-toggle="${m.id}" data-read="${m.is_read ? '1' : '0'}">${esc(t(m.is_read ? 'markUnread' : 'markRead'))}</button>
            <button class="btn small danger" data-msg-del="${m.id}">${esc(t('delete'))}</button>
          </div>
        </article>`).join('')}</div>`
      : `<p class="muted">${esc(t('noMessages'))}</p>`}
    </div>`;
  const refreshBadge = () => {
    document.querySelectorAll('.admin-sidebar [data-tab="messages"]').forEach(btn => {
      btn.innerHTML = `${esc(t('adminMessages'))}${state.adminUnreadMessages > 0 ? `<span class="admin-unread-badge">${state.adminUnreadMessages > 99 ? '99+' : state.adminUnreadMessages}</span>` : ''}`;
    });
  };
  refreshBadge();
  const readAll = document.getElementById('msgReadAll');
  if (readAll) readAll.onclick = async () => {
    await api('/api/admin/messages/read-all', { method: 'POST' });
    await renderAdminMessages(body);
  };
  body.querySelectorAll('[data-msg-toggle]').forEach(btn => {
    btn.onclick = async () => {
      const action = btn.dataset.read === '1' ? 'unread' : 'read';
      await api(`/api/admin/messages/${btn.dataset.msgToggle}/${action}`, { method: 'POST' });
      await renderAdminMessages(body);
    };
  });
  body.querySelectorAll('[data-msg-del]').forEach(btn => {
    btn.onclick = async () => {
      if (!confirm(t('confirmDelete'))) return;
      await api(`/api/admin/messages/${btn.dataset.msgDel}`, { method: 'DELETE' });
      await renderAdminMessages(body);
    };
  });
}

async function renderAdminSubscriptions(body) {
  // No dedicated admin subscriptions endpoint yet: show real counts from
  // /api/stats + per-user sub_count from /api/admin/users, nothing invented.
  const [stats, users] = await Promise.all([
    api('/api/stats').catch(() => ({})),
    api('/api/admin/users').catch(() => ({ items: [] })),
  ]);
  const items = (users.items || []).filter(u => (u.sub_count || 0) > 0)
    .sort((a, b) => (b.sub_count || 0) - (a.sub_count || 0));
  body.innerHTML = `<div class="stats">
      ${statCardHtml(stats.subscriptions, '订阅总数（产品订阅 + 规则订阅）')}
      ${statCardHtml((users.items || []).length, '注册用户')}
      ${statCardHtml(items.length, '有订阅的用户')}
    </div>
    <div class="panel"><h3>订阅管理</h3>
      <p class="muted">暂无独立的订阅管理接口：下表为各用户的订阅数量（来自用户管理接口），点「查看」可在用户详情里看其订阅产品与通知记录。游客订阅（邮箱/TG）只计入订阅总数。</p>
      ${items.length ? `<div class="table-scroll"><table class="admin"><thead><tr><th>${esc(t('email'))}</th><th>${esc(t('name'))}</th><th>Telegram</th><th>${esc(t('subCount'))}</th><th></th></tr></thead>
      <tbody>${items.map(u => `<tr><td class="mono">${esc(u.email)}</td><td>${esc(u.name || '—')}</td><td>${esc(u.telegram_username || '—')}</td><td>${u.sub_count || 0}</td>
      <td><a class="btn small" href="/admin?tab=users">查看</a></td></tr>`).join('')}</tbody></table></div>`
      : `<p class="muted">${esc(t('noSubscriptions'))}</p>`}
    </div>`;
}

async function renderAdminScrape(body) {
  body.innerHTML = `<div class="panel">
    <p class="muted">${esc(t('scrapeNote'))}</p>
    <form id="scrapeForm">
      <label>${esc(t('scrapeUrl'))} *</label>
      <input name="url" type="url" required placeholder="https://example.com">
      <p class="muted" style="margin-top:10px">${esc(t('scrapeModeSingleHint'))}</p>
      <div class="form-actions"><button class="btn primary" type="submit">${esc(t('scrapeStart'))}</button></div>
    </form>
    <div id="scrapeMsg"></div>
    <div id="scrapeResult"></div>
  </div>`;
  document.getElementById('scrapeForm').onsubmit = async (e) => {
    e.preventDefault();
    const msg = document.getElementById('scrapeMsg');
    const result = document.getElementById('scrapeResult');
    msg.innerHTML = `<p>${esc(t('loading'))}</p>`;
    result.innerHTML = '';
    const url = new FormData(e.target).get('url');
    const single = true;
    try {
      const d = await api('/api/admin/scrape', { method: 'POST', body: JSON.stringify({ url, single }) });
      msg.innerHTML = '';
      window.__scrapePreview = d;
      result.innerHTML = scrapeResultHtml(d, true);
      const applyBtn = document.getElementById('applyScrape');
      if (applyBtn) applyBtn.onclick = async () => {
        try {
          const r = await api('/api/admin/scrape/apply', { method: 'POST', body: JSON.stringify(window.__scrapePreview) });
          document.getElementById('applyMsg').innerHTML = `<span class="success">${esc(t('applied'))}: ${r.inserted} · ${esc(t('skippedDup'))}: ${r.skipped}</span>`;
        } catch (err) {
          document.getElementById('applyMsg').innerHTML = `<span class="error">${esc(err.code || err.message)}</span>`;
        }
      };
    } catch (err) {
      msg.innerHTML = `<div class="error">${esc(err.data && err.data.message ? err.data.message : (err.code || err.message))}</div>`;
    }
  };
}

// ---------------- scrape rules (rule library) ----------------
function ruleFormHtml(r) {
  const list = (arr) => (arr || []).join('\n');
  return `<form id="ruleForm" data-id="${r ? r.id : ''}">
    <label>${esc(t('ruleName'))} *</label>
    <input name="name" required value="${esc(r ? r.name : '')}">
    <label>${esc(t('ruleKind'))}</label>
    <select name="kind">${['selector', 'heading', 'label_prices', 'icon_specs', 'archive', 'archive_history', 'twin_dedup', 'four_specs'].map(k => `<option value="${k}" ${r && r.kind === k ? 'selected' : ''}>${esc(kindLabel(k))}</option>`).join('')}</select>
    <label>${esc(t('rulePriority'))}</label>
    <input name="priority" type="number" value="${r ? r.priority : 10}">
    <label><input name="enabled" type="checkbox" ${!r || r.enabled ? 'checked' : ''}> ${esc(t('ruleEnabled'))}</label>
    <label><input name="only_when_few" type="checkbox" ${r && r.only_when_few ? 'checked' : ''}> ${esc(t('ruleOnlyWhenFew'))}</label>
    <label>${esc(t('ruleUrlPatterns'))}</label>
    <textarea name="url_patterns" rows="2">${esc(list(r && r.url_patterns))}</textarea>
    <label>${esc(t('rulePagePatterns'))}</label>
    <textarea name="page_patterns" rows="2">${esc(list(r && r.page_patterns))}</textarea>
    <label>${esc(t('ruleSelectors'))}</label>
    <textarea name="selectors" rows="3">${esc(list(r && r.selectors))}</textarea>
    <label>${esc(t('ruleHeadingTags'))}</label>
    <input name="heading_tags" value="${esc(r ? r.heading_tags : '')}" placeholder="h2,h3">
    <div class="row" style="display:flex;gap:8px">
      <div style="flex:1"><label>name_selector</label><input name="name_selector" value="${esc(r && r.name_selector || '')}"></div>
      <div style="flex:1"><label>price_selector</label><input name="price_selector" value="${esc(r && r.price_selector || '')}"></div>
    </div>
    <div class="row" style="display:flex;gap:8px">
      <div style="flex:1"><label>spec_selector</label><input name="spec_selector" value="${esc(r && r.spec_selector || '')}"></div>
      <div style="flex:1"><label>buy_selector</label><input name="buy_selector" value="${esc(r && r.buy_selector || '')}"></div>
    </div>
    <label>${esc(t('scrapeProviderRule'))} provider_id</label>
    <input name="provider_id" type="number" min="0" value="${r && r.provider_id ? r.provider_id : ''}" placeholder="${esc(t('ruleShared'))}">
    <button class="btn primary" type="submit" style="margin-top:10px">${esc(t('save'))}</button>
    <span id="ruleFormMsg"></span>
  </form>`;
}

async function renderAdminScrapeLibrary(body) {
  const d = await api('/api/admin/scrape-library');
  const row = (a) => `<div class="card" style="padding:12px"><b>${esc(a.name)}</b> <span class="muted">${esc(a.host || a.kind)}</span><p class="muted" style="margin:6px 0 0">${esc(a.desc)}</p></div>`;
  body.innerHTML = `<h2>商家适配器</h2><div class="grid">${(d.adapters||[]).map(row).join('')}</div>
    <h2 style="margin-top:20px">通用模板</h2><div class="grid">${(d.templates||[]).map(row).join('')}</div>
    <h2 style="margin-top:20px">城市 / Logo 库</h2><p class="muted">已知城市 ${d.cities} 个（洲/国家/州自动识别）；Logo：${esc(d.logoRule||'')}</p>`;
}
async function renderAdminScrapeRules(body) {
  const d = await api('/api/admin/scrape-rules');
  const rules = d.rules || [];
  const shared = rules.filter(r => !r.provider_id);
  const scoped = rules.filter(r => r.provider_id);
  const row = (r) => `<tr data-id="${r.id}">
    <td>${esc(r.name)}</td><td>${esc(kindLabel(r.kind))}</td><td>${r.priority}</td>
    <td><input type="checkbox" data-enable="${r.id}" ${r.enabled ? 'checked' : ''}></td>
    <td>${esc((r.url_patterns || []).join(', '))}</td><td>${esc((r.page_patterns || []).join(', '))}</td>
    <td>${(r.selectors || []).length}</td>
    <td style="white-space:nowrap">
      <button class="btn small" data-edit="${r.id}">${esc(t('edit'))}</button>
      <button class="btn small" data-move="${r.id}|up">${esc(t('ruleMoveUp'))}</button>
      <button class="btn small" data-move="${r.id}|down">${esc(t('ruleMoveDown'))}</button>
      <button class="btn small danger" data-del="${r.id}">${esc(t('delete'))}</button>
    </td></tr>`;
  body.innerHTML = `<div class="panel">
    <h3>${esc(t('scrapeRules'))}</h3>
    <p class="muted">${esc(t('scrapeNote'))}</p>
    <h4>${esc(t('ruleShared'))}</h4>
    <div class="table-scroll"><table class="admin"><thead><tr><th>${esc(t('ruleName'))}</th><th>${esc(t('ruleKind'))}</th><th>${esc(t('rulePriority'))}</th><th>${esc(t('ruleEnabled'))}</th><th>${esc(t('ruleUrlPatterns'))}</th><th>${esc(t('rulePagePatterns'))}</th><th>${esc(t('ruleSelectors'))}</th><th>${esc(t('actions'))}</th></tr></thead><tbody>
    ${shared.map(row).join('')}</tbody></table></div>
    ${scoped.length ? `<h4>${esc(t('scrapeProviderRule'))}</h4>
    <div class="table-scroll"><table class="admin"><thead><tr><th>${esc(t('ruleName'))}</th><th>${esc(t('ruleKind'))}</th><th>${esc(t('rulePriority'))}</th><th>${esc(t('ruleEnabled'))}</th><th>${esc(t('ruleUrlPatterns'))}</th><th>${esc(t('rulePagePatterns'))}</th><th>${esc(t('ruleSelectors'))}</th><th>${esc(t('actions'))}</th></tr></thead><tbody>
    ${scoped.map(row).join('')}</tbody></table></div>` : ''}
    <h4 style="margin-top:20px">${esc(t('ruleAdd'))}</h4>
    <div id="ruleEditor"></div>
    <div id="ruleMsg"></div>
  </div>`;
  const editor = document.getElementById('ruleEditor');
  editor.innerHTML = ruleFormHtml(null);
  const bindForm = () => {
    const form = document.getElementById('ruleForm');
    form.onsubmit = async (e) => {
      e.preventDefault();
      const fd = new FormData(form);
      const split = (v) => (v || '').split('\n').map(s => s.trim()).filter(Boolean);
      const payload = {
        name: fd.get('name'), kind: fd.get('kind'), enabled: fd.get('enabled') === 'on',
        priority: Number(fd.get('priority') || 10), only_when_few: fd.get('only_when_few') === 'on',
        url_patterns: split(fd.get('url_patterns')), page_patterns: split(fd.get('page_patterns')),
        selectors: split(fd.get('selectors')), heading_tags: fd.get('heading_tags') || '',
        name_selector: fd.get('name_selector') || '', price_selector: fd.get('price_selector') || '',
        spec_selector: fd.get('spec_selector') || '', buy_selector: fd.get('buy_selector') || '',
      };
      const pid = fd.get('provider_id');
      if (pid) payload.provider_id = Number(pid);
      try {
        if (form.dataset.id) {
          await api('/api/admin/scrape-rules/' + form.dataset.id, { method: 'PUT', body: JSON.stringify(payload) });
        } else {
          await api('/api/admin/scrape-rules', { method: 'POST', body: JSON.stringify(payload) });
        }
        document.getElementById('ruleFormMsg').innerHTML = `<span class="success">${esc(t('ruleSaved'))}</span>`;
        await renderAdminScrapeRules(body);
      } catch (err) {
        document.getElementById('ruleFormMsg').innerHTML = `<span class="error">${esc(err.code || err.message)}</span>`;
      }
    };
  };
  bindForm();
  body.querySelectorAll('[data-enable]').forEach(cb => {
    cb.onchange = async () => {
      try { await api('/api/admin/scrape-rules/' + cb.dataset.enable, { method: 'PUT', body: JSON.stringify({ enabled: cb.checked }) }); }
      catch (err) { cb.checked = !cb.checked; alert(err.code || err.message); }
    };
  });
  body.querySelectorAll('[data-edit]').forEach(b => {
    b.onclick = () => {
      const r = rules.find(x => x.id === Number(b.dataset.edit));
      editor.innerHTML = `<h4>${esc(t('ruleEdit'))}: ${esc(r.name)}</h4>` + ruleFormHtml(r);
      bindForm();
      editor.scrollIntoView();
    };
  });
  body.querySelectorAll('[data-move]').forEach(b => {
    b.onclick = async () => {
      const [id, dir] = b.dataset.move.split('|');
      try { await api('/api/admin/scrape-rules/' + id + '/move', { method: 'POST', body: JSON.stringify({ direction: dir }) }); await renderAdminScrapeRules(body); }
      catch (err) { alert(err.code || err.message); }
    };
  });
  body.querySelectorAll('[data-del]').forEach(b => {
    b.onclick = async () => {
      if (!confirm(t('ruleDeleteConfirm'))) return;
      try { await api('/api/admin/scrape-rules/' + b.dataset.del, { method: 'DELETE' }); await renderAdminScrapeRules(body); }
      catch (err) { alert(err.code || err.message); }
    };
  });
}

// ---------------- provider scrape config ----------------
async function renderAdminProviderScrapeConfig(body, providerId) {
  const [providers, cfg, rules] = await Promise.all([
    api('/api/admin/providers'), api('/api/admin/providers/' + providerId + '/scrape-config'), api('/api/admin/scrape-rules'),
  ]);
  const pr = (providers.items || []).find(p => p.id === providerId);
  if (!pr) { body.innerHTML = `<div class="error">${esc(t('noResults'))}</div>`; return; }
  const c = cfg.config || {};
  const allRules = rules.rules || [];
  const list = (arr) => (arr || []).join('\n');
  const checkList = (ids, field) => allRules.map(r => `<label style="display:block"><input type="checkbox" name="${field}" value="${r.id}" ${ids.includes(r.id) ? 'checked' : ''}> ${esc(r.name)} (${esc(kindLabel(r.kind))}, ${r.priority})</label>`).join('');
  body.innerHTML = `<div class="panel">
    <h3>${esc(pr.name)} — ${esc(t('scrapeConfig'))}</h3>
    <p><button class="btn small" id="backProv">${esc(t('back'))}</button></p>
    ${cfg.saved ? '' : `<p class="muted">${esc(t('scrapeConfigNoSaved'))}</p>`}
    <form id="scrapeConfigForm">
      <label>${esc(t('scrapeConfigEntry'))}</label>
      <input name="entry_url" value="${esc(c.entry_url || '')}" placeholder="${esc(pr.website || '')}">
      <label><input name="use_sitemap" type="checkbox" ${c.use_sitemap !== false ? 'checked' : ''}> ${esc(t('scrapeConfigSitemap'))}</label>
      <label><input name="follow_links" type="checkbox" ${c.follow_links !== false ? 'checked' : ''}> ${esc(t('scrapeConfigFollowLinks'))}</label>
      <label>${esc(t('scrapeConfigExclude'))}</label>
      <textarea name="exclude_patterns" rows="3">${esc(list(c.exclude_patterns))}</textarea>
      <label>${esc(t('scrapeConfigInclude'))}</label>
      <textarea name="include_patterns" rows="3">${esc(list(c.include_patterns))}</textarea>
      <div class="row" style="display:flex;gap:8px">
        <div style="flex:1"><label>${esc(t('scrapeConfigMaxPages'))}</label><input name="max_pages" type="number" min="1" value="${c.max_pages || 60}"></div>
        <div style="flex:1"><label>${esc(t('scrapeConfigMaxProducts'))}</label><input name="max_products" type="number" min="1" value="${c.max_products || 500}"></div>
      </div>
      <h4>${esc(t('scrapePrefer'))}</h4>
      ${checkList(c.prefer_rules || [], 'prefer')}
      <h4>${esc(t('scrapeDisable'))}</h4>
      ${checkList(c.disable_rules || [], 'disable')}
      <p><a href="/admin?tab=rules">${esc(t('scrapeRules'))} →</a></p>
      <div style="margin-top:10px">
        <button class="btn primary" type="submit">${esc(t('save'))}</button>
        <button class="btn" type="button" id="resetCfg">${esc(t('scrapeConfigReset'))}</button>
        <span id="cfgMsg"></span>
      </div>
    </form>
    <h4 style="margin-top:20px">${esc(t('scrapeTest'))}</h4>
    <p class="muted">${esc(t('scrapeTestHint'))}</p>
    <button class="btn primary" id="runTest">${esc(t('scrapeTestRun'))}</button>
    <div id="testMsg"></div>
    <div id="testResult"></div>
  </div>`;
  document.getElementById('backProv').onclick = () => { navigate('/admin?tab=providers'); };
  const readForm = () => {
    const fd = new FormData(document.getElementById('scrapeConfigForm'));
    const split = (v) => (v || '').split('\n').map(s => s.trim()).filter(Boolean);
    return {
      entry_url: fd.get('entry_url') || '', use_sitemap: fd.get('use_sitemap') === 'on', follow_links: fd.get('follow_links') === 'on',
      exclude_patterns: split(fd.get('exclude_patterns')), include_patterns: split(fd.get('include_patterns')),
      max_pages: Number(fd.get('max_pages') || 60), max_products: Number(fd.get('max_products') || 500),
      prefer_rules: fd.getAll('prefer').map(Number), disable_rules: fd.getAll('disable').map(Number),
    };
  };
  document.getElementById('scrapeConfigForm').onsubmit = async (e) => {
    e.preventDefault();
    try {
      await api('/api/admin/providers/' + providerId + '/scrape-config', { method: 'PUT', body: JSON.stringify(readForm()) });
      document.getElementById('cfgMsg').innerHTML = `<span class="success">${esc(t('scrapeConfigSaved'))}</span>`;
    } catch (err) {
      document.getElementById('cfgMsg').innerHTML = `<span class="error">${esc(err.code || err.message)}</span>`;
    }
  };
  document.getElementById('resetCfg').onclick = async () => {
    try {
      await api('/api/admin/providers/' + providerId + '/scrape-config', { method: 'PUT', body: 'null' });
      await renderAdminProviderScrapeConfig(body, providerId);
    } catch (err) { alert(err.code || err.message); }
  };
  document.getElementById('runTest').onclick = async () => {
    const msg = document.getElementById('testMsg');
    const result = document.getElementById('testResult');
    msg.innerHTML = `<p>${esc(t('loading'))}</p>`;
    result.innerHTML = '';
    try {
      const d = await api('/api/admin/providers/' + providerId + '/scrape-test', { method: 'POST', body: JSON.stringify({ config: readForm() }) });
      msg.innerHTML = '';
      result.innerHTML = scrapeResultHtml(d, false);
    } catch (err) {
      msg.innerHTML = `<div class="error">${esc(err.data && err.data.message ? err.data.message : (err.code || err.message))}</div>`;
    }
  };
}

// Merge an edited subset of nav-tags back into the full list, keeping the
// positions of the other items. `match` is a kind string or a predicate.
// Added items append after the last position of that kind; removed items
// drop their positions.
function mergeNavTags(full, edited, match) {
  const isMatch = typeof match === 'function' ? match : (t) => t.kind === match;
  const positions = [];
  full.forEach((t, i) => { if (isMatch(t)) positions.push(i); });
  const result = [];
  let j = 0;
  const posSet = new Set(positions);
  for (let i = 0; i < full.length; i++) {
    if (posSet.has(i)) {
      if (j < edited.length) result.push(edited[j++]);
    } else {
      result.push(full[i]);
    }
  }
  if (j < edited.length) {
    const rest = edited.slice(j);
    let lastIdx = -1;
    result.forEach((t, i) => { if (isMatch(t)) lastIdx = i; });
    if (lastIdx >= 0) result.splice(lastIdx + 1, 0, ...rest);
    else result.push(...rest);
  }
  return result;
}

// 导航设置：已从独立管理页挪进系统设置，与横幅设置统一管理。
// 导航菜单（非专题项）与专题标签共用同一份 nav-tags 数据：一次拉取、
// 一次保存，避免两处各自保存互相覆盖。行编辑、上移/下移、删除、
// 新增专题与原来完全一致。
async function renderSettingsNavigation(sb) {
  const [d, lib] = await Promise.all([api('/api/admin/nav-tags'), api('/api/admin/tags')]);
  const full = d.items || [];
  const boundByNav = {};
  ((lib.tags || [])).forEach(e => { if (e && e.type === 'nav' && e.navId) boundByNav[e.navId] = e.name; });
  let items = full.filter(t => t.kind !== 'topic');
  let tags = full.filter(t => t.kind === 'topic');
  sb.innerHTML = `<div class="panel" id="navPanel"></div><div class="panel" id="tagPanel"></div>
    <div class="form-actions">
      <span id="navAllMsg"></span>
      <button class="btn primary" id="saveNavAllBtn">${esc(t('save'))}</button>
    </div>`;
  const navPanel = document.getElementById('navPanel');
  const tagPanel = document.getElementById('tagPanel');
  const readNavRows = () => {
    navPanel.querySelectorAll('[data-row]').forEach((rowEl) => {
      const i = Number(rowEl.dataset.row);
      const tag = items[i];
      const get = (f) => rowEl.querySelector(`[data-f="${f}"]`);
      // Built-in rows (home/providers/ranking) carry a labelKey: their
      // name comes from i18n, the input is disabled and nothing is
      // written back — otherwise saving would store an empty label.
      if (get('label') && !tag.labelKey) tag.label = get('label').value;
    });
  };
  const readTagRows = () => {
    tagPanel.querySelectorAll('[data-row]').forEach((rowEl) => {
      const i = Number(rowEl.dataset.row);
      const tag = tags[i];
      const get = (f) => rowEl.querySelector(`[data-f="${f}"]`);
      if (get('label')) tag.label = get('label').value;
      if (get('title')) tag.title = get('title').value;
      if (get('desc')) tag.desc = get('desc').value;
      const m = tag.match || (tag.match = {});
      const mode = get('matchMode') ? get('matchMode').value : 'keyword';
      const vals = (get('matchValues') ? get('matchValues').value : '').split(',').map(s => s.trim()).filter(Boolean);
      m.keywords = mode === 'keyword' ? vals : [];
      m.tags = mode === 'tag' ? vals : [];
      m.minPrice = get('minPrice') && get('minPrice').value !== '' ? Number(get('minPrice').value) : null;
      m.maxPrice = get('maxPrice') && get('maxPrice').value !== '' ? Number(get('maxPrice').value) : null;
      delete tag.labelKey; delete tag.titleKey; delete tag.descKey;
    });
  };
  // Built-in rows store a labelKey, not a label, so the name box must
  // show the resolved i18n name (tagLabel): showing tag.label alone
  // left 首页 / 商家 / 排行 blank. The name is not editable for these
  // rows — it follows the current language — so the input is disabled.
  const navRowHtml = (tag, i) => `<div class="panel" data-row="${i}" style="margin-bottom:12px">
      <div class="row" style="display:flex;gap:8px;flex-wrap:wrap;align-items:end">
        <div style="flex:1;min-width:140px"><label>${esc(t('navTagName'))}</label><input data-f="label" value="${esc(tag.labelKey ? t(tag.labelKey) : (tag.label || ''))}"${tag.labelKey ? ' disabled' : ''}></div>
        <div style="min-width:110px"><label>ID</label><input value="${esc(tag.id)}" disabled></div>
        <div style="min-width:110px"><label>${esc(t('navTagMatch'))}</label><input value="${esc(tag.kind)}" disabled></div>
        <div style="display:flex;gap:4px">
          <button class="btn small" data-up="${i}" ${i === 0 ? 'disabled' : ''}>\u2191 ${esc(t('moveUp'))}</button>
          <button class="btn small" data-down="${i}" ${i === items.length - 1 ? 'disabled' : ''}>\u2193 ${esc(t('moveDown'))}</button>
          <button class="btn small danger" data-del="${i}" ${tag.id === 'home' ? 'disabled' : ''}>${esc(t('delete'))}</button>
        </div>
      </div>
    </div>`;
  const renderNavPanel = () => {
    navPanel.innerHTML = `<h3>${esc(t('navSettings'))}</h3>
      <div id="navRows">${items.map(navRowHtml).join('')}</div>`;
    navPanel.querySelectorAll('[data-up]').forEach(b => { b.onclick = () => { readNavRows(); const i = Number(b.dataset.up); [items[i - 1], items[i]] = [items[i], items[i - 1]]; renderNavPanel(); }; });
    navPanel.querySelectorAll('[data-down]').forEach(b => { b.onclick = () => { readNavRows(); const i = Number(b.dataset.down); [items[i + 1], items[i]] = [items[i], items[i + 1]]; renderNavPanel(); }; });
    navPanel.querySelectorAll('[data-del]').forEach(b => { b.onclick = () => { readNavRows(); items.splice(Number(b.dataset.del), 1); renderNavPanel(); }; });
  };
  const tagRowHtml = (tag, i) => {
    const m = tag.match || {};
    const mode = (m.tags && m.tags.length) ? 'tag' : 'keyword';
    const values = mode === 'tag' ? (m.tags || []).join(', ') : (m.keywords || []).join(', ');
    return `<div class="panel" data-row="${i}" style="margin-bottom:12px">
      <div class="row" style="display:flex;gap:8px;flex-wrap:wrap;align-items:end">
        <div style="flex:1;min-width:140px"><label>${esc(t('navTagName'))}</label><input data-f="label" value="${esc(tag.label || '')}"></div>
        <div style="min-width:110px"><label>ID</label><input value="${esc(tag.id)}" disabled></div>
        <div style="min-width:110px"><label>${esc(t('navTagMatch'))}</label><input value="${esc(tag.kind)}" disabled></div>
        <div style="display:flex;gap:4px">
          <button class="btn small" data-up="${i}" ${i === 0 ? 'disabled' : ''}>\u2191 ${esc(t('moveUp'))}</button>
          <button class="btn small" data-down="${i}" ${i === tags.length - 1 ? 'disabled' : ''}>\u2193 ${esc(t('moveDown'))}</button>
          <button class="btn small danger" data-del="${i}">${esc(t('delete'))}</button>
        </div>
      </div>
      <div class="row" style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px">
        <div style="flex:1;min-width:140px"><label>${esc(t('navTagTitle'))}</label><input data-f="title" value="${esc(tag.title || '')}"></div>
        <div style="flex:2;min-width:180px"><label>${esc(t('navTagDesc'))}</label><input data-f="desc" value="${esc(tag.desc || '')}"></div>
      </div>
      <div class="row" style="display:flex;gap:8px;flex-wrap:wrap;margin-top:8px">
        <div style="min-width:130px"><label>${esc(t('matchMode'))}</label><select data-f="matchMode">
          <option value="keyword" ${mode === 'keyword' ? 'selected' : ''}>${esc(t('matchByKeyword'))}</option>
          <option value="tag" ${mode === 'tag' ? 'selected' : ''}>${esc(t('matchByTag'))}</option>
        </select></div>
        <div style="flex:2;min-width:180px"><label>${esc(t('matchKeywords'))} / ${esc(t('matchTags'))}</label><input data-f="matchValues" value="${esc(values)}" placeholder="CN2, 9929"></div>
        <div style="min-width:100px"><label>${esc(t('minPrice'))}</label><input type="number" step="0.01" data-f="minPrice" value="${m.minPrice != null ? m.minPrice : ''}"></div>
        <div style="min-width:100px"><label>${esc(t('maxPrice'))}</label><input type="number" step="0.01" data-f="maxPrice" value="${m.maxPrice != null ? m.maxPrice : ''}"></div>
      </div>
      ${boundByNav[tag.id] ? `<div class="row" style="margin-top:8px"><span class="muted">${esc(t('tagNavBound'))}：${esc(boundByNav[tag.id])}</span></div>` : ''}
    </div>`;
  };
  const renderTagPanel = () => {
    tagPanel.innerHTML = `<h3>${esc(t('tagSettings'))}</h3>
      <div id="tagRows">${tags.map(tagRowHtml).join('')}</div>
      <div style="display:flex;gap:8px;margin-top:12px;flex-wrap:wrap;align-items:center">
        <button class="btn" id="addTagBtn">${esc(t('addNavTag'))}</button>
      </div>`;
    tagPanel.querySelectorAll('[data-up]').forEach(b => { b.onclick = () => { readTagRows(); const i = Number(b.dataset.up); [tags[i - 1], tags[i]] = [tags[i], tags[i - 1]]; renderTagPanel(); }; });
    tagPanel.querySelectorAll('[data-down]').forEach(b => { b.onclick = () => { readTagRows(); const i = Number(b.dataset.down); [tags[i + 1], tags[i]] = [tags[i], tags[i + 1]]; renderTagPanel(); }; });
    tagPanel.querySelectorAll('[data-del]').forEach(b => { b.onclick = () => { readTagRows(); tags.splice(Number(b.dataset.del), 1); renderTagPanel(); }; });
    document.getElementById('addTagBtn').onclick = () => {
      readTagRows();
      tags.push({ id: 'tag-' + Date.now(), label: '', kind: 'topic', title: '', desc: '', match: { keywords: [], tags: [], virtualizations: [], cpuModels: [], diskTypes: [], minPrice: null, maxPrice: null } });
      renderTagPanel();
    };
  };
  renderNavPanel();
  renderTagPanel();
  document.getElementById('saveNavAllBtn').onclick = async () => {
    readNavRows(); readTagRows();
    try {
      const merged = mergeNavTags(mergeNavTags(full, items, (x) => x.kind !== 'topic'), tags, 'topic');
      await api('/api/admin/nav-tags', { method: 'PUT', body: JSON.stringify({ items: merged }) });
      state.navTags = null;
      await loadNavTags();
      renderNav();
      document.getElementById('navAllMsg').innerHTML = `<span class="success">${esc(t('saved'))}</span>`;
    } catch (err) {
      document.getElementById('navAllMsg').innerHTML = `<span class="error">${esc(err.code || err.message)}</span>`;
    }
  };
}

// 标签库：产品标签的统一词库，已提为后台主菜单（与系统设置平级）。
// 产品编辑时只能从库里勾选（多选），不能手写自由文本。改名、删除由
// 后端同步更新已引用该标签的产品与专题，不留脏数据。
// Location library grouping: continent → country → region entries.
// Group order follows first appearance in the library; entries with no
// continent and no country land in the unclassified group, last.
function groupLocations(locs) {
  const groups = [];
  const byKey = new Map();
  for (const e of locs || []) {
    const continent = e.continent || '';
    const country = e.country || '';
    const key = continent + '\x00' + country;
    let g = byKey.get(key);
    if (!g) {
      g = { continent, country, entries: [] };
      byKey.set(key, g);
      groups.push(g);
    }
    g.entries.push(e);
  }
  groups.sort((a, b) => {
    const au = !a.continent && !a.country;
    const bu = !b.continent && !b.country;
    return (au ? 1 : 0) - (bu ? 1 : 0);
  });
  return groups;
}

// "香港 · 中国 · 亚洲" — region first, then country, then continent;
// empty parts are skipped, so same-named regions stay distinguishable.
function locPath(e) {
  return [e.name, e.country || '', e.continent || ''].filter(Boolean).join(' · ');
}

// ---- Location cascade browser (tag settings) ----
// The location library is browsed as Country → State → City panels.
// Data comes from the DB location entries, organized via LOC_CITY
// (city -> flag/country/state). A DB location not in LOC_CITY falls
// back to its stored country, then to 未分类. Only countries/states
// that actually contain library entries are shown.

// Resolve one DB location entry to its cascade position.
// Returns { flag, countryKey, countryZh, countryEn, stateZh, stateEn }.
// countryKey '' means 未分类 (no country known).
function locCascadePos(e) {
  const info = LOC_CITY[e.name];
  if (info) {
    return { flag: info[0], countryKey: info[2], countryZh: info[1], countryEn: info[2], stateZh: info[4], stateEn: info[5] };
  }
  const c = (e.country || '').trim();
  if (c) return { flag: '', countryKey: c, countryZh: c, countryEn: c, stateZh: '', stateEn: '' };
  return { flag: '', countryKey: '', countryZh: '', countryEn: '', stateZh: '', stateEn: '' };
}

// Build the cascade tree from DB location entries.
// [{ key, flag, labelZh, labelEn,
//    states: [{ key, labelZh, labelEn, cities: [entry] }],
//    cities: [entry] }] — cities directly under a country have no state.
function buildLocCascade(locEntries) {
  const countries = [];
  const byCountry = new Map();
  const getCountry = (pos) => {
    let c = byCountry.get(pos.countryKey);
    if (!c) {
      c = { key: pos.countryKey, flag: pos.flag, labelZh: pos.countryZh, labelEn: pos.countryEn, states: [], cities: [] };
      byCountry.set(pos.countryKey, c);
      countries.push(c);
    }
    return c;
  };
  for (const e of locEntries || []) {
    const pos = locCascadePos(e);
    const c = getCountry(pos);
    if (pos.stateZh || pos.stateEn) {
      const sKey = pos.stateEn || pos.stateZh;
      let s = c.states.find(x => x.key === sKey);
      if (!s) {
        s = { key: sKey, labelZh: pos.stateZh, labelEn: pos.stateEn, cities: [] };
        c.states.push(s);
      }
      s.cities.push(e);
    } else {
      c.cities.push(e);
    }
  }
  // Sort: classified countries first (by label), 未分类 last; states and
  // cities alphabetically by display name.
  const labelOf = (x) => (LANG === 'zh' && x.labelZh) ? x.labelZh : (x.labelEn || x.labelZh);
  const cityLabel = (e) => {
    const info = LOC_CITY[e.name];
    if (info && LANG === 'zh' && info[3]) return info[3];
    return e.name;
  };
  countries.sort((a, b) => {
    if (!a.key && b.key) return 1;
    if (a.key && !b.key) return -1;
    return labelOf(a).localeCompare(labelOf(b));
  });
  for (const c of countries) {
    c.states.sort((a, b) => labelOf(a).localeCompare(labelOf(b)));
    c.states.forEach(s => s.cities.sort((a, b) => cityLabel(a).localeCompare(cityLabel(b))));
    c.cities.sort((a, b) => cityLabel(a).localeCompare(cityLabel(b)));
  }
  return countries;
}

// What level of one location entry does the query match?
// 'city' | 'state' | 'country' | null. Matches on Chinese or English
// names (city, state, country) via LOC_CITY, plus the DB entry's own
// stored country for cities not in LOC_CITY.
function locMatchKind(e, q) {
  const ql = (q || '').trim().toLowerCase();
  if (!ql) return null;
  const has = (s) => s && String(s).toLowerCase().includes(ql);
  const info = LOC_CITY[e.name];
  if (info) {
    if (has(e.name) || has(info[3])) return 'city';
    if (has(info[4]) || has(info[5])) return 'state';
    if (has(info[1]) || has(info[2])) return 'country';
    return null;
  }
  if (has(e.name)) return 'city';
  if (has(e.country)) return 'country';
  if (has(e.continent)) return 'country';
  return null;
}

// Filter the cascade tree to branches containing a match for q.
// A country/state is kept if it has a matching entry; a city is kept
// only if it matches itself.
function filterLocCascade(tree, q) {
  const out = [];
  for (const c of tree) {
    const states = [];
    for (const s of c.states) {
      const cities = s.cities.filter(e => locMatchKind(e, q));
      if (cities.length) states.push({ ...s, cities });
    }
    const cities = c.cities.filter(e => locMatchKind(e, q));
    if (states.length || cities.length) out.push({ ...c, states, cities });
  }
  return out;
}

// Best match path for q: the most specific match wins (city > state >
// country). Returns { countryKey, stateKey, cityName, kind } or null.
function locBestMatch(tree, q) {
  let stateMatch = null, countryMatch = null;
  for (const c of tree) {
    for (const s of c.states) {
      for (const e of s.cities) {
        const k = locMatchKind(e, q);
        if (k === 'city') return { countryKey: c.key, stateKey: s.key, cityName: e.name, kind: 'city' };
        if (k === 'state' && !stateMatch) stateMatch = { countryKey: c.key, stateKey: s.key, cityName: null, kind: 'state' };
        if (k === 'country' && !countryMatch) countryMatch = { countryKey: c.key, stateKey: null, cityName: null, kind: 'country' };
      }
    }
    for (const e of c.cities) {
      const k = locMatchKind(e, q);
      if (k === 'city') return { countryKey: c.key, stateKey: null, cityName: e.name, kind: 'city' };
      if (k === 'country' && !countryMatch) countryMatch = { countryKey: c.key, stateKey: null, cityName: null, kind: 'country' };
    }
  }
  return stateMatch || countryMatch;
}

// Bind the cascading location browser into `box` (the [data-loc-cascade]
// container in the tag settings page). `opts` carries the pieces the
// cascade needs from renderSettingsTagLibrary: editBox, tags, idxByName,
// rowHtml, countUsage, usageText, reload, msg.
// Panels: country | state | city. Hovering (mouseenter) a country/state
// opens its child panel to the right; tapping works the same via click.
// Clicking a city selects it (like the custom tag chips: click again to
// deselect) and shows its edit row (name/continent/country + save/delete)
// in the edit container below the cascade.
function bindLocCascade(box, locEntries, opts) {
  const fullTree = buildLocCascade(locEntries);
  const editBox = opts.editBox;
  const st = { q: '', activeCountry: null, activeState: null, selected: null };
  const labelOf = (x) => (LANG === 'zh' && x.labelZh) ? x.labelZh : (x.labelEn || x.labelZh);
  const countryLabel = (c) => c.key ? labelOf(c) : t('tagUnclassified');
  const cityCount = (c) => c.states.reduce((n, s) => n + s.cities.length, 0) + c.cities.length;
  const curTree = () => st.q ? filterLocCascade(fullTree, st.q) : fullTree;
  const findCountry = (tree, key) => tree.find(c => c.key === key);
  const findState = (c, key) => c ? c.states.find(s => s.key === key) : null;

  box.innerHTML = `<div class="loc-cascade-search"><input data-loc-search placeholder="${esc(t('locCascadeSearchPh'))}" autocomplete="off"></div>
    <div class="muted" style="margin-bottom:10px">${esc(t('locCascadeHint'))}</div>
    <div class="loc-cascade" data-panels></div>`;
  const panelsEl = box.querySelector('[data-panels]');
  const searchInput = box.querySelector('[data-loc-search]');

  const countryRow = (c) => `<button type="button" class="loc-cascade-row" data-country="${esc(c.key)}"><span class="lbl">${c.flag ? esc(c.flag) + ' ' : ''}${esc(countryLabel(c))}</span><span class="count">${cityCount(c)}</span><span class="arrow">›</span></button>`;
  const stateRow = (s) => `<button type="button" class="loc-cascade-row" data-state="${esc(s.key)}"><span class="lbl">${esc(labelOf(s))}</span><span class="count">${s.cities.length}</span><span class="arrow">›</span></button>`;
  const cityRow = (e) => {
    const u = opts.countUsage(e);
    return `<button type="button" class="loc-cascade-row${st.selected === e.name ? ' selected' : ''}" data-city="${esc(e.name)}"><span class="lbl">${esc(formatLocationFull(e.name))}</span><span class="count" title="${esc(opts.usageText(e))}">${u.products}</span></button>`;
  };
  const makePanel = (titleHtml, innerHtml) => {
    const p = document.createElement('div');
    p.className = 'loc-cascade-panel';
    p.innerHTML = `<h4>${titleHtml}</h4>${innerHtml}`;
    return p;
  };
  const setPanel = (slot, el) => {
    const existing = panelsEl.querySelector(`[data-slot="${slot}"]`);
    if (el) el.dataset.slot = slot;
    if (existing) {
      if (el) existing.replaceWith(el);
      else existing.remove();
    } else if (el) {
      panelsEl.appendChild(el);
    }
  };
  const setActiveRow = (container, attr, key) => {
    container.querySelectorAll('.loc-cascade-row').forEach(r => r.classList.toggle('active', r.dataset[attr] === key));
  };
  const bindCountryRows = (panel) => {
    panel.querySelectorAll('[data-country]').forEach(r => {
      const key = r.dataset.country;
      r.addEventListener('mouseenter', () => activateCountry(key));
      r.addEventListener('click', () => activateCountry(key));
    });
  };
  const bindStateRows = (panel) => {
    panel.querySelectorAll('[data-state]').forEach(r => {
      const key = r.dataset.state;
      r.addEventListener('mouseenter', () => activateState(key));
      r.addEventListener('click', () => activateState(key));
    });
    panel.querySelectorAll('[data-city]').forEach(r => {
      r.addEventListener('click', () => selectCity(r.dataset.city));
    });
  };
  const bindCityRows = (panel) => {
    panel.querySelectorAll('[data-city]').forEach(r => {
      r.addEventListener('click', () => selectCity(r.dataset.city));
    });
  };

  function renderCountryPanel() {
    const tree = curTree();
    const inner = tree.length ? tree.map(countryRow).join('') : `<div class="muted" style="padding:10px 12px">${esc(t('locCascadeNoMatch'))}</div>`;
    const p = makePanel(esc(t('country')), inner);
    setPanel('country', p);
    bindCountryRows(p);
    if (st.activeCountry) setActiveRow(p, 'country', st.activeCountry);
  }

  function activateCountry(key) {
    if (st.activeCountry === key && panelsEl.querySelector('[data-slot="state"]')) return;
    st.activeCountry = key;
    st.activeState = null;
    const c = findCountry(curTree(), key);
    const countryPanel = panelsEl.querySelector('[data-slot="country"]');
    if (countryPanel) setActiveRow(countryPanel, 'country', key);
    if (!c) { setPanel('state', null); setPanel('city', null); return; }
    const inner = c.states.map(stateRow).join('') + c.cities.map(cityRow).join('');
    const p = makePanel((c.flag ? esc(c.flag) + ' ' : '') + esc(countryLabel(c)), inner);
    setPanel('state', p);
    bindStateRows(p);
    setPanel('city', null);
  }

  function activateState(key) {
    if (st.activeState === key && panelsEl.querySelector('[data-slot="city"]')) return;
    st.activeState = key;
    const c = st.activeCountry ? findCountry(curTree(), st.activeCountry) : null;
    const s = findState(c, key);
    const statePanel = panelsEl.querySelector('[data-slot="state"]');
    if (statePanel) setActiveRow(statePanel, 'state', key);
    if (!s) { setPanel('city', null); return; }
    const p = makePanel(esc(labelOf(s)), s.cities.map(cityRow).join(''));
    setPanel('city', p);
    bindCityRows(p);
  }

  function selectCity(name) {
    st.selected = (st.selected === name) ? null : name;
    panelsEl.querySelectorAll('[data-city]').forEach(r => r.classList.toggle('selected', r.dataset.city === st.selected));
    renderEdit();
  }

  // Save/delete binding for the selected city's edit row — the same
  // actions the old flat location rows offered, now shown on demand.
  function bindEditRow(container, idx) {
    const saveBtn = container.querySelector('[data-save]');
    const delBtn = container.querySelector('[data-del]');
    if (saveBtn) saveBtn.onclick = async () => {
      const row = container.querySelector(`[data-row="${saveBtn.dataset.save}"]`);
      const name = row.querySelector('[data-f="name"]').value.trim();
      const ent = opts.tags[Number(saveBtn.dataset.save)];
      const old = ent.name;
      if (!name) return;
      const body = { old, name };
      const contEl = row.querySelector('[data-f="continent"]');
      const countryEl = row.querySelector('[data-f="country"]');
      if (contEl && countryEl) {
        body.continent = contEl.value.trim();
        body.country = countryEl.value.trim();
        if (name === old && body.continent === (ent.continent || '') && body.country === (ent.country || '')) return;
      } else if (name === old) {
        return;
      }
      try {
        const r = await api('/api/admin/tags', { method: 'PUT', body: JSON.stringify(body) });
        await opts.reload();
        opts.msg(`<span class="success">${esc(t('tagSyncDone').replace('{p}', r.products_updated).replace('{t}', r.topics_updated))}</span>`);
      } catch (err) {
        opts.msg(`<span class="error">${esc(err.code || err.message)}</span>`);
      }
    };
    if (delBtn) delBtn.onclick = async () => {
      const ent = opts.tags[Number(delBtn.dataset.del)];
      if (!confirm(opts.usageText(ent) + '\n' + t('tagDeleteConfirm'))) return;
      try {
        await api('/api/admin/tags?name=' + encodeURIComponent(ent.name), { method: 'DELETE' });
        await opts.reload();
      } catch (err) {
        opts.msg(`<span class="error">${esc(err.code || err.message)}</span>`);
      }
    };
  }

  function renderEdit() {
    if (!st.selected) {
      editBox.innerHTML = `<div class="muted">${esc(t('locCascadeEditHint'))}</div>`;
      return;
    }
    const entry = (locEntries || []).find(e => e.name === st.selected);
    if (!entry) { editBox.innerHTML = ''; return; }
    const idx = opts.idxByName.get(entry.name);
    editBox.innerHTML = opts.rowHtml(entry, idx);
    bindEditRow(editBox, idx);
  }

  function highlightMatch(m) {
    let row = null;
    if (m.kind === 'city' && m.cityName) {
      row = panelsEl.querySelector(`[data-city="${CSS.escape(m.cityName)}"]`);
    } else if (m.kind === 'state' && m.stateKey) {
      row = panelsEl.querySelector(`[data-state="${CSS.escape(m.stateKey)}"]`);
    } else if (m.kind === 'country') {
      row = panelsEl.querySelector(`[data-country="${CSS.escape(m.countryKey)}"]`);
    }
    if (row) {
      row.classList.add('highlight');
      try { row.scrollIntoView({ block: 'nearest' }); } catch (_) {}
    }
  }

  searchInput.addEventListener('input', () => {
    st.q = searchInput.value.trim();
    st.activeCountry = null;
    st.activeState = null;
    renderCountryPanel();
    setPanel('state', null);
    setPanel('city', null);
    if (!st.q) return;
    const m = locBestMatch(curTree(), st.q);
    if (!m) return;
    activateCountry(m.countryKey);
    if (m.stateKey) activateState(m.stateKey);
    highlightMatch(m);
  });

  renderCountryPanel();
  renderEdit();
}

// Custom tags are shown as selectable chips in one box (not one panel
// per tag): click toggles selection (multi), the delete button removes
// all selected at once, double-click renames inline. The selection set
// lives outside renderSettingsTagLibrary so it survives the reload after
// a batch delete — failed names stay selected.
const selectedCustomTags = new Set();

function customChipBoxHtml(customRows) {
  return `<div class="tag-chip-box" data-chip-box>${customRows.length ? customRows.map(({ entry }) => `<button type="button" class="tag-chip" data-chip="${esc(entry.name)}">${esc(entry.name)}</button>`).join('') : `<span class="muted">${esc(t('noResults'))}</span>`}</div>
    <div style="display:flex;gap:8px;margin-top:8px;align-items:center;flex-wrap:wrap">
      <button class="btn danger" data-chip-del disabled>${esc(t('deleteSelected'))}</button>
      <span class="muted">${esc(t('tagChipHint'))}</span>
    </div>`;
}

function bindCustomChipBox(box, api, reload, msg) {
  // Drop names that no longer exist (e.g. deleted elsewhere); failed
  // batch deletes keep their names because those chips still exist.
  for (const n of [...selectedCustomTags]) {
    if (!box.querySelector(`[data-chip="${CSS.escape(n)}"]`)) selectedCustomTags.delete(n);
  }
  const delBtn = box.querySelector('[data-chip-del]');
  const syncDelBtn = () => {
    const n = selectedCustomTags.size;
    delBtn.disabled = n === 0;
    delBtn.textContent = n ? `${t('deleteSelected')} (${n})` : t('deleteSelected');
  };
  box.querySelectorAll('[data-chip]').forEach(chip => {
    if (selectedCustomTags.has(chip.dataset.chip)) chip.classList.add('selected');
    chip.onclick = () => {
      const name = chip.dataset.chip;
      if (selectedCustomTags.has(name)) selectedCustomTags.delete(name);
      else selectedCustomTags.add(name);
      chip.classList.toggle('selected', selectedCustomTags.has(name));
      syncDelBtn();
    };
    chip.ondblclick = () => {
      const old = chip.dataset.chip;
      if (chip.querySelector('input')) return;
      const input = document.createElement('input');
      input.value = old;
      chip.textContent = '';
      chip.appendChild(input);
      input.focus();
      input.select();
      let done = false;
      let saving = false;
      const finish = (restore) => {
        if (done) return;
        done = true;
        if (restore) chip.textContent = old;
      };
      input.addEventListener('keydown', async (e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          if (done || saving) return;
          const name = input.value.trim();
          if (!name || name === old) { finish(true); return; }
          saving = true;
          try {
            const r = await api('/api/admin/tags', { method: 'PUT', body: JSON.stringify({ old, name }) });
            selectedCustomTags.delete(old);
            done = true;
            await reload();
            msg(`<span class="success">${esc(t('tagSyncDone').replace('{p}', r.products_updated).replace('{t}', r.topics_updated))}</span>`);
          } catch (err) {
            saving = false;
            finish(true);
            msg(`<span class="error">${esc(err.code || err.message)}</span>`);
          }
        }
        if (e.key === 'Escape') { e.preventDefault(); if (!saving) finish(true); }
      });
      input.addEventListener('blur', () => { if (!saving) setTimeout(() => finish(true), 0); });
    };
  });
  delBtn.onclick = async () => {
    const names = [...selectedCustomTags];
    if (!names.length) return;
    if (!confirm(t('tagBatchDeleteConfirm').replace('{n}', names.length))) return;
    const failed = [];
    for (const name of names) {
      try {
        await api('/api/admin/tags?name=' + encodeURIComponent(name), { method: 'DELETE' });
        selectedCustomTags.delete(name);
      } catch (err) {
        failed.push(name);
      }
    }
    await reload();
    if (failed.length) {
      msg(`<span class="error">${esc(t('tagBatchDeleteFailed').replace('{n}', failed.length).replace('{names}', failed.join('、')))}</span>`);
    }
  };
  syncDelBtn();
}

async function renderSettingsTagLibrary(sb) {
  const [lib, prodList] = await Promise.all([
    api('/api/admin/tags'), api('/api/admin/products'),
  ]);
  let tags = (lib.tags || []).map(e => typeof e === 'string' ? { name: e, type: 'custom' } : e);
  const products = prodList.items || [];
  const tagNames = tags.map(e => e.name);
  const orphans = [...new Set(products.flatMap(p => p.tags || []))].filter(x => !tagNames.includes(x));
  const orphanLocations = [...new Set(products.flatMap(p => p.locations || []))].filter(x => !tagNames.includes(x));
  // Site locations in use: a library city lights up when a product
  // names it (English or Chinese form). No counts are shown.
  const siteLocs = new Set();
  products.forEach(p => (p.locations || []).forEach(l => siteLocs.add(String(l).toLowerCase())));
  const isLit = (entry) => {
    if (siteLocs.has(entry.name.toLowerCase())) return true;
    const info = LOC_CITY[entry.name];
    return !!(info && info[3] && siteLocs.has(info[3].toLowerCase()));
  };
  const locLabel = (entry) => {
    const info = LOC_CITY[entry.name];
    return (LANG === 'zh' && info && info[3]) ? info[3] : entry.name;
  };
  // Edit-mode + expanded-continent state survives re-renders.
  const state = renderSettingsTagLibrary._state || (renderSettingsTagLibrary._state = {
    customEdit: false, locEdit: false, openContinents: null,
  });
  const customEntries = tags.filter(e => e.type === 'custom');
  const locEntries = tags.filter(e => e.type === 'location');
  // Group locations 洲 → 国家 → 城市, continents in fixed order.
  const CONTINENT_ORDER = ['美洲', '欧洲', '亚洲', '大洋洲', '非洲', ''];
  const byContinent = new Map();
  locEntries.forEach(e => {
    const cont = e.continent || '';
    if (!byContinent.has(cont)) byContinent.set(cont, new Map());
    const byCountry = byContinent.get(cont);
    const country = e.country || '';
    if (!byCountry.has(country)) byCountry.set(country, []);
    byCountry.get(country).push(e);
  });
  const continents = [...byContinent.keys()].sort((a, b) =>
    CONTINENT_ORDER.indexOf(a) - CONTINENT_ORDER.indexOf(b));
  if (!state.openContinents) {
    // Default: expand continents that contain a lit city.
    state.openContinents = new Set(continents.filter(c =>
      [...byContinent.get(c).values()].flat().some(isLit)));
  }
  const chipHtml = (entry, editing, extraCls) =>
    `<button type="button" class="taglib-chip ${extraCls || ''}${editing ? ' editing' : ''}" data-tag="${esc(entry.name)}">${esc(entry.type === 'location' ? locLabel(entry) : entry.name)}${editing ? ' ×' : ''}</button>`;
  sb.innerHTML = `<div class="panel">
    <h3>${esc(t('tagLibrary'))}</h3>
    <p class="muted">${esc(t('tagNavHiddenNote'))}</p>
    <div id="tagMsg"></div>
    <div style="display:grid;gap:16px;margin-top:12px">
      <section class="taglib-box">
        <div class="taglib-head"><h4>${esc(t('tagGroupCustom'))}</h4>
          <button type="button" class="btn small${state.customEdit ? ' primary' : ''}" data-toggle-custom>${state.customEdit ? '完成' : esc(t('edit'))}</button></div>
        <div class="taglib-inner">
          <div class="taglib-chips" data-custom-chips>
            ${customEntries.length ? customEntries.map(e => chipHtml(e, state.customEdit)).join('') : `<span class="muted">${esc(t('noResults'))}</span>`}
          </div>
          <form class="taglib-add" data-add-custom>
            <input name="name" placeholder="输入新标签，回车添加…" required>
            <button class="btn primary" type="submit">+ ${esc(t('tagAdd'))}</button>
          </form>
        </div>
      </section>
      <section class="taglib-box">
        <div class="taglib-head"><h4>${esc(t('tagTypeLocation'))}</h4>
          <button type="button" class="btn small${state.locEdit ? ' primary' : ''}" data-toggle-loc>${state.locEdit ? '完成' : esc(t('edit'))}</button></div>
        <div class="taglib-inner">
          ${continents.map(cont => {
            const open = state.openContinents.has(cont);
            const byCountry = byContinent.get(cont);
            return `<div class="taglib-continent">
              <button type="button" class="taglib-continent-head${open ? ' open' : ''}" data-continent="${esc(cont)}">
                <span>${esc(cont || t('tagUnclassified'))}</span><span class="chev">${open ? '收起 ∧' : '展开 ∨'}</span>
              </button>
              ${open ? [...byCountry.entries()].map(([country, entries]) => {
                const countryLit = entries.some(isLit);
                return `<div class="taglib-country">
                  <div class="taglib-country-name${countryLit ? ' lit' : ''}">${esc(country || t('tagUnclassified'))}</div>
                  <div class="taglib-chips">${entries.map(e => chipHtml(e, state.locEdit, isLit(e) ? 'lit' : 'dim')).join('')}</div>
                </div>`;
              }).join('') : ''}
            </div>`;
          }).join('')}
          <form class="taglib-add" data-add-loc>
            <input name="name" placeholder="输入城市，回车添加（自动归入洲/国家）…" required>
            <button class="btn primary" type="submit">+ 添加位置</button>
          </form>
        </div>
      </section>
    </div>
    ${orphans.length ? `<h3 style="margin-top:20px">${esc(t('tagOrphans'))}</h3>
    <p class="muted">${esc(t('tagOrphansHint'))}</p>
    <div>${orphans.map((name, i) => `<span class="tag" style="margin:0 6px 6px 0">${esc(name)} <button class="btn small" data-adopt="${i}">${esc(t('tagAdopt'))}</button></span>`).join('')}</div>` : ''}
    ${orphanLocations.length ? `<h3 style="margin-top:20px">${esc(t('tagOrphanLocations'))}</h3>
    <p class="muted">${esc(t('tagOrphanLocationsHint'))}</p>
    <div>${orphanLocations.map((name, i) => `<span class="tag" style="margin:0 6px 6px 0">${esc(name)} <button class="btn small" data-adopt-loc="${i}">${esc(t('tagAdopt'))}</button></span>`).join('')}</div>` : ''}
  </div>`;
  const reload = async () => { await renderSettingsTagLibrary(sb); };
  const msg = (html) => { const el = document.getElementById('tagMsg'); if (el) el.innerHTML = html; };
  const deleteTag = async (name) => {
    if (!confirm(t('tagDeleteConfirm'))) return;
    try {
      await api('/api/admin/tags?name=' + encodeURIComponent(name), { method: 'DELETE' });
      await reload();
    } catch (err) { msg(`<span class="error">${esc(err.code || err.message)}</span>`); }
  };
  sb.querySelector('[data-toggle-custom]').onclick = () => { state.customEdit = !state.customEdit; renderSettingsTagLibrary(sb); };
  sb.querySelector('[data-toggle-loc]').onclick = () => { state.locEdit = !state.locEdit; renderSettingsTagLibrary(sb); };
  sb.querySelectorAll('[data-continent]').forEach(b => {
    b.onclick = () => {
      const c = b.dataset.continent;
      if (state.openContinents.has(c)) state.openContinents.delete(c);
      else state.openContinents.add(c);
      renderSettingsTagLibrary(sb);
    };
  });
  if (state.customEdit) {
    sb.querySelectorAll('[data-custom-chips] [data-tag]').forEach(chip => {
      chip.onclick = () => deleteTag(chip.dataset.tag);
    });
  }
  if (state.locEdit) {
    sb.querySelectorAll('.taglib-country [data-tag]').forEach(chip => {
      chip.onclick = () => deleteTag(chip.dataset.tag);
    });
  }
  const bindAdd = (selector, type) => {
    const form = sb.querySelector(selector);
    if (!form) return;
    form.onsubmit = async (e) => {
      e.preventDefault();
      const name = new FormData(form).get('name').trim();
      if (!name) return;
      try {
        await api('/api/admin/tags', { method: 'POST', body: JSON.stringify({ name, type }) });
        await reload();
      } catch (err) { msg(`<span class="error">${esc(err.code || err.message)}</span>`); }
    };
  };
  bindAdd('[data-add-custom]', 'custom');
  bindAdd('[data-add-loc]', 'location');
  sb.querySelectorAll('[data-adopt]').forEach(b => {
    b.onclick = async () => {
      try {
        await api('/api/admin/tags', { method: 'POST', body: JSON.stringify({ name: orphans[Number(b.dataset.adopt)], type: 'custom' }) });
        await reload();
      } catch (err) { msg(`<span class="error">${esc(err.code || err.message)}</span>`); }
    };
  });
  sb.querySelectorAll('[data-adopt-loc]').forEach(b => {
    b.onclick = async () => {
      try {
        await api('/api/admin/tags', { method: 'POST', body: JSON.stringify({ name: orphanLocations[Number(b.dataset.adoptLoc)], type: 'location' }) });
        await reload();
      } catch (err) { msg(`<span class="error">${esc(err.code || err.message)}</span>`); }
    };
  });
}

async function renderAdminProviders(body) {
  const [d, prodList] = await Promise.all([api('/api/admin/providers'), api('/api/admin/products')]);
  const counts = {};
  (prodList.items || []).forEach(p => { counts[p.provider_id] = (counts[p.provider_id] || 0) + 1; });
  body.innerHTML = `<div class="panel" id="providerTemplatesPanel">
    <h3>模板一键添加商家</h3>
    <div id="providerTemplates"><p class="muted">${esc(t('loading'))}</p></div>
    <h3 class="panel-subhead">按链接添加产品</h3>
    <form id="addProductFromUrlForm" class="inline-form">
      <select name="provider_id" required>
        <option value="">选择商家 *</option>
        ${d.items.map(pr => `<option value="${pr.id}">${esc(pr.name)}</option>`).join('')}
      </select>
      <input name="url" type="url" required placeholder="产品链接 https://… *">
      <input name="name" placeholder="产品名称（可选）">
      <button class="btn primary" type="submit">添加产品</button>
    </form>
    <div id="fromUrlMsg"></div>
  </div>
  <div class="panel">
    <h3>${esc(t('adminProviders'))}</h3>
    <div class="table-scroll"><table class="admin"><thead><tr>
      <th>${esc(t('name'))}</th><th>${esc(t('website'))}</th><th>${esc(t('company'))}</th><th>${esc(t('founded'))}</th>
      <th>支付方式</th><th>${esc(t('rating'))}</th><th>${esc(t('premium'))}</th><th>${esc(t('tgContact'))}</th><th>${esc(t('regionLabel'))}</th><th>${esc(t('defaultProvider'))}</th><th>${esc(t('products'))}</th><th>${esc(t('actions'))}</th>
    </tr></thead><tbody>
    ${d.items.map(pr => `<tr data-id="${pr.id}">
      <td><input value="${esc(pr.name)}" data-f="name"></td>
      <td><input value="${esc(pr.website || '')}" data-f="website" style="width:170px"></td>
      <td><input value="${esc(pr.company || '')}" data-f="company"></td>
      <td><input type="number" value="${pr.founded || ''}" data-f="founded" style="width:70px"></td>
      <td style="white-space:nowrap">${['PayPal','支付宝','微信','Visa','Mastercard','USDT','银联'].map(m=>`<label style="margin-right:6px"><input type="checkbox" data-pay="${m}" ${(pr.payment_methods||'').includes(m)?'checked':''}>${m}</label>`).join('')}</td>
      <td><input type="number" step="0.1" min="0" max="5" value="${pr.rating || 0}" data-f="rating" style="width:60px"></td>
      <td><input type="checkbox" data-f="premium" ${pr.premium ? 'checked' : ''}></td>
      <td><input value="${esc(pr.telegram || '')}" data-f="telegram" style="width:120px" placeholder="@username"></td>
      <td><select data-f="region">
        <option value="" ${!pr.region ? 'selected' : ''}>${esc(t('regionUnset'))}</option>
        <option value="domestic" ${pr.region === 'domestic' ? 'selected' : ''}>${esc(t('domestic'))}</option>
        <option value="overseas" ${pr.region === 'overseas' ? 'selected' : ''}>${esc(t('overseas'))}</option>
      </select></td>
      <td><input type="checkbox" data-f="is_default" ${pr.is_default ? 'checked' : ''}></td>
      <td style="white-space:nowrap"><button class="btn small" data-products="${pr.id}">${esc(t('products'))} (${counts[pr.id] || 0})</button> <button class="btn small" data-scrape-cfg="${pr.id}">${esc(t('scrapeConfigBtn'))}</button></td>
      <td style="white-space:nowrap">
        <button class="btn small primary" data-save="${pr.id}">${esc(t('save'))}</button>
        <button class="btn small danger" data-del="${pr.id}">${esc(t('delete'))}</button>
      </td></tr>
      <tr data-id="${pr.id}" data-info-row>
        <td colspan="12" style="white-space:normal">
          <label>商家介绍 <input value="${esc(pr.description || '')}" data-f="description" style="width:38%"></label>
          <label>联系邮箱 <input value="${esc(pr.contact_email || '')}" data-f="contact_email" style="width:180px"></label>
          <label>退款政策 <input value="${esc(pr.refund_policy || '')}" data-f="refund_policy" style="width:28%"></label>
        </td>
      </tr>`).join('')}
    </tbody></table></div>
    <h3 style="margin-top:20px">${esc(t('addProvider'))}</h3>
    <form id="addProviderForm" class="inline-form">
      <input name="name" required placeholder="${esc(t('name'))} *" style="flex:2">
      <input name="website" placeholder="${esc(t('website'))}" style="flex:2">
      <input name="company" placeholder="${esc(t('company'))}" style="flex:1">
      <button class="btn primary" type="submit">${esc(t('add'))}</button>
    </form>
    <div id="provMsg"></div>
  </div>`;
  body.querySelectorAll('[data-products]').forEach(b => {
    b.onclick = () => { navigate('/admin?tab=providers&provider=' + b.dataset.products); };
  });
  body.querySelectorAll('[data-scrape-cfg]').forEach(b => {
    b.onclick = () => { navigate('/admin?tab=providers&provider=' + b.dataset.scrapeCfg + '&scrapeConfig=1'); };
  });
  body.querySelectorAll('[data-edit-prod]').forEach(b => {
    b.onclick = () => {
      const tr = body.querySelector(`tr[data-id="${b.dataset.editProd}"]`);
      tr.querySelectorAll('[data-f]').forEach(el => { el.disabled = false; });
      const linkRow = body.querySelector(`tr[data-links="${b.dataset.editProd}"]`);
      if (linkRow) linkRow.querySelectorAll('[data-f]').forEach(el => { el.disabled = false; });
      b.hidden = true;
      tr.querySelector('[data-save]').hidden = false;
    };
  });
  body.querySelectorAll('[data-save]').forEach(b => {
    b.onclick = async () => {
      const tr = body.querySelector(`tr[data-id="${b.dataset.save}"]`);
      const get = (f) => { const el = tr.querySelector(`[data-f="${f}"]`); return el.type === 'checkbox' ? el.checked : el.value; };
      await api('/api/admin/providers/' + b.dataset.save, { method: 'PUT', body: JSON.stringify({
        name: get('name'), website: get('website'), company: get('company'),
        founded: get('founded') ? Number(get('founded')) : null, rating: Number(get('rating') || 0), premium: get('premium'),
        telegram: get('telegram') || null, region: get('region') || null, is_default: get('is_default'), payment_methods: [...tr.querySelectorAll('[data-pay]:checked')].map(el=>el.dataset.pay).join(' '),
        description: (body.querySelector(`tr[data-id="${b.dataset.save}"][data-info-row] [data-f="description"]`) || {}).value || '',
        contact_email: (body.querySelector(`tr[data-id="${b.dataset.save}"][data-info-row] [data-f="contact_email"]`) || {}).value || '',
        refund_policy: (body.querySelector(`tr[data-id="${b.dataset.save}"][data-info-row] [data-f="refund_policy"]`) || {}).value || '',
      }) });
      document.getElementById('provMsg').innerHTML = `<div class="success">${esc(t('saved'))}</div>`;
    };
  });
  body.querySelectorAll('[data-del]').forEach(b => {
    b.onclick = async () => {
      if (!confirm(t('confirmDelete'))) return;
      await api('/api/admin/providers/' + b.dataset.del, { method: 'DELETE' });
      route(true);
    };
  });
  // Provider templates (new backend endpoint; tolerate absence).
  (async () => {
    const box = document.getElementById('providerTemplates');
    try {
      const td = await api('/api/admin/provider-templates');
      const templates = td.templates || td.items || [];
      if (!templates.length) { box.innerHTML = '<p class="muted">暂无可用模板。</p>'; return; }
      box.innerHTML = `<div class="template-grid">${templates.map(tp => `
        <div class="template-card">
          <b>${esc(tp.name || tp.key || '')}</b>
          ${tp.website ? `<span class="muted template-site">${esc(tp.website)}</span>` : ''}
          ${tp.description ? `<p class="muted">${esc(tp.description)}</p>` : ''}
          <button class="btn small primary" type="button" data-template="${esc(tp.key || tp.slug || '')}">一键添加</button>
        </div>`).join('')}</div><div id="templateMsg"></div>`;
      box.querySelectorAll('[data-template]').forEach(b => {
        b.onclick = async () => {
          b.disabled = true;
          try {
            await api('/api/admin/providers/from-template', { method: 'POST', body: JSON.stringify({ template: b.dataset.template }) });
            route(true);
          } catch (err) {
            b.disabled = false;
            document.getElementById('templateMsg').innerHTML = `<div class="error">${esc(err.code || err.message)}</div>`;
          }
        };
      });
    } catch {
      box.innerHTML = '<p class="muted">模板接口暂不可用（/api/admin/provider-templates），后端上线后可在此一键添加常见商家。</p>';
    }
  })();
  document.getElementById('addProductFromUrlForm').onsubmit = async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const msg = document.getElementById('fromUrlMsg');
    try {
      await api('/api/admin/products/from-url', { method: 'POST', body: JSON.stringify({
        provider_id: Number(fd.get('provider_id')), url: String(fd.get('url') || '').trim(),
        name: String(fd.get('name') || '').trim(),
      }) });
      msg.innerHTML = '<div class="success">已添加，正在刷新…</div>';
      route(true);
    } catch (err) {
      msg.innerHTML = `<div class="error">${esc(err.code || err.message)}</div>`;
    }
  };
  document.getElementById('addProviderForm').onsubmit = async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    await api('/api/admin/providers', { method: 'POST', body: JSON.stringify({ name: fd.get('name'), website: fd.get('website'), company: fd.get('company') }) });
    route(true);
  };
}

// 产品管理是商家管理下的子菜单：一个商家就是一个分组，产品只在所属
// 商家的分组下管理。后端接口、数据库、API 字段一律不动，这里只按
// provider_id 在前端过滤；新增/保存时 provider_id 固定为当前分组商家。
// Product tag picker: library tags grouped by type, plus a locations
// section. Checking a "nav" tag classifies the product into the topic
// it follows; custom tags do not classify; location tags set the
// product's locations. Older string entries are treated as custom.
// Locations the product already carries but that are not in the library
// (e.g. from scraping) show up as checked free-form boxes, so saving
// never drops them silently.
function tagPickerHtml(library, productTags, productLocations) {
  const entries = (library || []).map(e => typeof e === 'string' ? { name: e, type: 'custom' } : e);
  const navLib = entries.filter(e => e.type === 'nav');
  const customLib = entries.filter(e => e.type !== 'nav' && e.type !== 'location');
  const locLib = entries.filter(e => e.type === 'location');
  const boxes = (list, attr, selected) => `<div style="display:flex;gap:10px;flex-wrap:wrap">${list.map(e => `<label style="display:flex;gap:4px;align-items:center"><input type="checkbox" data-${attr}="${esc(e.name)}" style="width:auto" ${(selected || []).includes(e.name) ? 'checked' : ''}> ${esc(e.name)}</label>`).join('')}</div>`;
  let html = '';
  if (navLib.length) html += `<div class="muted" style="margin-bottom:4px">${esc(t('tagGroupNav'))}</div>` + boxes(navLib, 'tag', productTags);
  const locNames = new Set(locLib.map(e => e.name));
  const freeLocs = (productLocations || []).filter(x => !locNames.has(x));
  const locBox = (e) => `<label style="display:flex;gap:4px;align-items:center"><input type="checkbox" data-location="${esc(e.name)}" style="width:auto" ${(productLocations || []).includes(e.name) ? 'checked' : ''}> ${esc(e.name)}</label>`;
  html += `<div class="muted" style="margin:8px 0 4px">${esc(t('tagTypeLocation'))}</div>`;
  // One shared boxes container keeps bindLocationPicker's lookup working:
  // groups render inside it, free locations follow at the end.
  html += `<div data-location-boxes>`;
  for (const g of groupLocations(locLib)) {
    const unclassified = !g.continent && !g.country;
    if (unclassified) {
      html += `<div class="muted" style="margin:6px 0 2px">${esc(t('tagUnclassified'))}</div>`;
    } else {
      if (g.continent) html += `<div style="font-weight:700;margin:6px 0 2px">${esc(g.continent)}</div>`;
      if (g.country) html += `<div class="muted" style="margin:4px 0 2px 12px">${esc(g.country)}</div>`;
    }
    html += `<div style="display:flex;gap:10px;flex-wrap:wrap">${g.entries.map(locBox).join('')}</div>`;
  }
  if (freeLocs.length) html += `<div style="display:flex;gap:10px;flex-wrap:wrap">${freeLocs.map(name => `<label style="display:flex;gap:4px;align-items:center"><input type="checkbox" data-location="${esc(name)}" data-free="1" style="width:auto" checked> ${esc(name)}</label>`).join('')}</div>`;
  html += `</div>`;
  html += `<div style="margin-top:6px;max-width:280px">
      <input data-location-input placeholder="${esc(t('locationInputPh'))}" autocomplete="off">
      <div data-location-suggest style="display:none;margin-top:6px"></div>
    </div>
    <p class="muted" style="margin:4px 0 0">${esc(t('locationInputHint'))}</p>`;
  if (customLib.length) html += `<div class="muted" style="margin:8px 0 4px">${esc(t('tagGroupCustom'))}</div>` + boxes(customLib, 'tag', productTags);
  return html;
}

// Location-library matcher for the product editor input: a query
// matches an entry by its English city name, or (via LOC_CITY) by its
// Chinese city/state/country name or its English state/country name.
// Typing "洛杉矶", "加利福尼亚" or "美国" therefore surfaces
// "Los Angeles"; entries not in LOC_CITY match by English name only.
function locEntryMatches(e, q) {
  if (e.name.toLowerCase().includes(q)) return true;
  // Library entries may be named in Chinese (洛杉矶) or English
  // (Los Angeles); resolve both to the LOC_CITY record so partial
  // input like 洛杉 / los / 加利 / 美国 all match.
  const info = LOC_CITY[e.name] || Object.values(LOC_CITY).find(v => v[3] === e.name);
  if (info && [info[1], info[2], info[3], info[4], info[5]].some(v => v && v.toLowerCase().includes(q))) return true;
  return [e.continent, e.country, e.state].some(v => v && v.toLowerCase().includes(q));
}

// Location input inside one product picker row: typing filters the
// location library by substring and offers matches; Enter or a click
// adds the value. A value with no library match is still added as a
// free-form location (scraped location names are arbitrary, the library
// must not restrict them). Added values become checked boxes, so the
// row's save button submits them with the rest.
// When the typed text matches a library entry (e.g. Chinese "洛杉矶"
// matching "Los Angeles"), the ENTRY's English city name is added, so
// the card display can resolve its flag + country; the raw typed text
// is only added when nothing matches.
function bindLocationPicker(row, library) {
  const input = row.querySelector('[data-location-input]');
  const suggest = row.querySelector('[data-location-suggest]');
  const boxes = row.querySelector('[data-location-boxes]');
  if (!input || !suggest || !boxes) return;
  const locEntries = (library || []).filter(e => e && e.type === 'location');
  const findBox = (name) => Array.from(boxes.querySelectorAll('[data-location]')).find(el => el.dataset.location === name);
  const addLocation = (name) => {
    name = (name || '').trim();
    if (!name) return;
    const box = findBox(name);
    if (box) { box.checked = true; return; }
    const label = document.createElement('label');
    label.style.cssText = 'display:flex;gap:4px;align-items:center';
    const boxEl = document.createElement('input');
    boxEl.type = 'checkbox';
    boxEl.style.width = 'auto';
    boxEl.checked = true;
    boxEl.dataset.location = name;
    boxEl.dataset.free = '1';
    label.appendChild(boxEl);
    label.appendChild(document.createTextNode(' ' + name));
    boxes.appendChild(label);
  };
  const hideSuggest = () => { suggest.style.display = 'none'; suggest.innerHTML = ''; };
  const matchesFor = (q) => {
    const lib = locEntries.filter(e => locEntryMatches(e, q));
    // Also surface known cities not yet in the library (typing 洛杉
    // matches 洛杉矶/Los Angeles even before it is added there).
    const known = Object.entries(LOC_CITY)
      .filter(([en, info]) => !lib.some(e => e.name === en || e.name === info[3]))
      .filter(([en, info]) => en.toLowerCase().includes(q) || [info[1], info[2], info[3], info[4], info[5]].some(v => v && v.toLowerCase().includes(q)))
      .map(([en]) => ({ name: en, type: 'location' }));
    return [...lib, ...known];
  };
  input.addEventListener('input', () => {
    const q = input.value.trim().toLowerCase();
    if (!q) { hideSuggest(); return; }
    const matches = matchesFor(q);
    if (!matches.length) { hideSuggest(); return; }
    suggest.innerHTML = '';
    matches.slice(0, 8).forEach(e => {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = 'btn small';
      b.style.margin = '0 6px 6px 0';
      // Full hierarchy ("🇺🇸美国 加利福尼亚 洛杉矶") so the user sees
      // the country association before adding it; entries not in
      // LOC_CITY keep the old "city · country · continent" path.
      b.textContent = LOC_CITY[e.name] ? formatLocationFull(e.name) : locPath(e);
      b.onclick = () => { addLocation(e.name); input.value = ''; hideSuggest(); input.focus(); };
      suggest.appendChild(b);
    });
    suggest.style.display = 'block';
  });
  input.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      // Resolve to the matched library entry's English city name
      // ("洛杉矶" -> "Los Angeles") so the card shows flag + country;
      // with no match, keep adding the typed value as-is.
      const matches = matchesFor(input.value.trim().toLowerCase());
      addLocation(matches.length ? matches[0].name : input.value);
      input.value = '';
      hideSuggest();
    }
    if (e.key === 'Escape') hideSuggest();
  });
  input.addEventListener('blur', () => setTimeout(hideSuggest, 150));
}

async function renderAdminProviderProducts(body, providerId) {
  const [provs, d, lib] = await Promise.all([api('/api/admin/providers'), api('/api/admin/products'), api('/api/admin/tags')]);
  const library = lib.tags || [];
  const pr = (provs.items || []).find(p => p.id === providerId);
  if (!pr) {
    body.innerHTML = `<div class="error">${esc(t('notFound'))}</div><p><a class="btn" href="/admin?tab=providers">\u2190 ${esc(t('backToList'))}</a></p>`;
    return;
  }
  const items = (d.items || []).filter(p => p.provider_id === providerId);
  const inStock = items.filter(p => p.stock === 'in').length;
  body.innerHTML = `<div class="panel">
    <p class="admin-crumb"><a href="/admin?tab=providers">${esc(t('adminProviders'))}</a> / <b>${esc(pr.name)}</b> \u00b7 ${esc(t('products'))}</p>
    <h3>${esc(pr.name)} \u2014 ${esc(t('providerProducts'))} (${items.length})</h3>
    <p class="muted">${esc(pr.website || '')} \u00b7 ${esc(t('inStock'))}: ${inStock}</p>
    <div class="table-scroll"><table class="admin"><thead><tr>
      <th>${esc(t('products'))}</th><th>${esc(t('cpu'))}</th><th>${esc(t('ram'))}</th>
      <th>${esc(t('storage'))}</th><th>${esc(t('traffic'))}</th><th>${esc(t('price'))}</th><th>${esc(t('stock'))}</th><th>推荐</th><th>${esc(t('tags'))}</th><th>${esc(t('actions'))}</th>
    </tr></thead><tbody>
    ${items.length ? items.map(p => `<tr data-id="${p.id}">
      <td><input value="${esc(p.name)}" data-f="name" style="width:150px" disabled></td>
      <td><input type="number" value="${p.cpu ?? ''}" data-f="cpu" disabled style="width:55px"></td>
      <td><input type="number" value="${p.ram_mb ?? ''}" data-f="ram_mb" disabled style="width:65px"></td>
      <td><input type="number" step="0.1" value="${p.storage_gb ?? ''}" data-f="storage_gb" disabled style="width:65px"></td>
      <td><input type="number" step="0.1" value="${p.traffic_gb ?? ''}" data-f="traffic_gb" disabled style="width:65px"></td>
      <td><input type="number" step="0.01" value="${p.price_month ?? ''}" data-f="price_month" disabled style="width:70px"></td>
      <td><select data-f="stock" disabled>
        <option value="in" ${p.stock === 'in' ? 'selected' : ''}>${esc(t('inStock'))}</option>
        <option value="out" ${p.stock === 'out' ? 'selected' : ''}>${esc(t('outOfStock'))}</option>
        <option value="unknown" ${p.stock === 'unknown' || p.stock === 'need_login' || p.stock === 'need_verify' ? 'selected' : ''}>${esc((p.stock === 'need_login' || p.stock === 'need_verify') ? t(p.stock === 'need_verify' ? 'needVerifyStock' : 'needLoginStock') : t('unknownStock'))}</option>
      </select></td>
      <td><input type="checkbox" data-f="featured" disabled ${p.featured ? 'checked' : ''} style="width:auto"></td>
      <td style="white-space:nowrap"><button class="btn small" data-tags="${p.id}">${esc(t('tags'))} (${(p.tags || []).length})</button></td>
      <td style="white-space:nowrap">
        <button class="btn small" data-edit-prod="${p.id}">编辑</button>
        <button class="btn small primary" data-save="${p.id}" hidden>${esc(t('save'))}</button>
        <button class="btn small danger" data-del="${p.id}">${esc(t('delete'))}</button>
      </td></tr>
      <tr data-links="${p.id}"><td colspan="10">
        <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center">
          <label class="muted">购买链接</label>
          <input value="${esc(p.buy_url || '')}" data-f="buy_url" placeholder="https://…（可加 aff 参数）" disabled style="flex:2;min-width:260px">
          <label class="muted">来源链接</label>
          <input value="${esc(p.source_url || '')}" data-f="source_url" placeholder="https://…" disabled style="flex:2;min-width:260px">
        </div>
      </td></tr>
      <tr class="tag-picker" data-picker="${p.id}" hidden><td colspan="10">
        ${tagPickerHtml(library, p.tags, p.locations)}
        <div style="display:flex;gap:8px;margin-top:8px"><button class="btn small primary" data-tags-save="${p.id}">${esc(t('save'))}</button></div>
      </td></tr>`).join('') : `<tr><td colspan="9">${esc(t('noResults'))}</td></tr>`}
    </tbody></table></div>
    <h3 style="margin-top:20px">${esc(t('addProduct'))}</h3>
    <form id="addProductForm" style="display:flex;gap:8px;flex-wrap:wrap">
      <input name="name" required placeholder="${esc(t('products'))} *" style="flex:2">
      <input name="cpu" type="number" placeholder="CPU" style="width:70px">
      <input name="ram_gb" type="number" step="0.5" placeholder="内存GB" style="width:90px">
      <input name="price_month" type="number" step="0.01" placeholder="月付$" style="width:90px">
      <input name="price_year" type="number" step="0.01" placeholder="年付$" style="width:90px">
      <input name="storage_gb" type="number" placeholder="硬盘GB" style="width:90px">
      <input name="traffic_tb" type="number" step="0.5" placeholder="流量TB" style="width:90px">
      <input name="ipv4" type="number" placeholder="IPv4数" style="width:80px">
      <input name="ipv6" type="number" placeholder="IPv6数" style="width:80px">
      <input name="port_speed" placeholder="端口 如1Gbps" style="width:110px">
      <select name="virtualization" style="width:110px"><option value="">容器类型</option><option>KVM</option><option>LXC</option><option>OpenVZ</option><option>VMware</option><option>Hyper-V</option></select>
      <input name="cpu_model" placeholder="CPU型号" style="width:130px">
      <select name="arch" style="width:100px"><option value="">架构</option><option>x86_64</option><option>ARM64</option></select>
      <input name="disk_type" placeholder="硬盘类型 SSD/NVMe/HDD" style="width:150px">
      <input name="location" placeholder="机房 如 Los Angeles" style="width:160px">
      <input name="promo_code" placeholder="优惠码" style="width:120px">
      <input name="buy_url" placeholder="购买链接（可加 aff）" style="flex:2">
      <input name="source_url" placeholder="来源链接" style="flex:2">
      <button class="btn primary" type="submit">${esc(t('add'))}</button>
    </form>
    <div id="prodMsg"></div>
    <p style="margin-top:14px"><button class="btn" id="stockCheckBtn">${esc(t('stockCheckNow'))}</button> <span id="stockCheckMsg"></span></p>
    <p style="margin-top:14px"><a class="btn" href="/admin?tab=providers">\u2190 ${esc(t('backToList'))}</a></p>
  </div>`;
  body.querySelectorAll('[data-edit-prod]').forEach(b => {
    b.onclick = () => {
      const tr = body.querySelector(`tr[data-id="${b.dataset.editProd}"]`);
      tr.querySelectorAll('[data-f]').forEach(el => { el.disabled = false; });
      b.hidden = true;
      tr.querySelector('[data-save]').hidden = false;
    };
  });
  body.querySelectorAll('[data-save]').forEach(b => {
    b.onclick = async () => {
      const tr = body.querySelector(`tr[data-id="${b.dataset.save}"]`);
      const linkRow = body.querySelector(`tr[data-links="${b.dataset.save}"]`);
      const get = (f) => tr.querySelector(`[data-f="${f}"]`).value;
      const getLink = (f) => linkRow ? linkRow.querySelector(`[data-f="${f}"]`).value.trim() : '';
      try {
        await api('/api/admin/products/' + b.dataset.save, { method: 'PUT', body: JSON.stringify({
          name: get('name'), provider_id: providerId,
          cpu: get('cpu') ? Number(get('cpu')) : null, ram_mb: get('ram_mb') ? Number(get('ram_mb')) : null,
          storage_gb: get('storage_gb') ? Number(get('storage_gb')) : null,
          traffic_gb: get('traffic_gb') ? Number(get('traffic_gb')) : null,
          price_month: get('price_month') ? Number(get('price_month')) : null, stock: get('stock'), featured: tr.querySelector('[data-f="featured"]').checked,
          buy_url: getLink('buy_url') || null, source_url: getLink('source_url') || null,
        }) });
      } catch (e) {
        document.getElementById('prodMsg').innerHTML = `<div class="error">${esc(e.code === 'invalid_url' ? '链接格式不对，需 http(s):// 开头' : (e.code || e.message))}</div>`;
        return;
      }
      document.getElementById('prodMsg').innerHTML = `<div class="success">${esc(t('saved'))}</div>`;
    };
  });
  body.querySelectorAll('[data-del]').forEach(b => {
    b.onclick = async () => {
      if (!confirm(t('confirmDelete'))) return;
      await api('/api/admin/products/' + b.dataset.del, { method: 'DELETE' });
      route(true);
    };
  });
  body.querySelectorAll('[data-tags]').forEach(b => {
    b.onclick = () => {
      const row = body.querySelector(`tr[data-picker="${b.dataset.tags}"]`);
      if (row) row.hidden = !row.hidden;
    };
  });
  body.querySelectorAll('tr[data-picker]').forEach(row => bindLocationPicker(row, library));
  body.querySelectorAll('[data-tags-save]').forEach(b => {
    b.onclick = async () => {
      const row = body.querySelector(`tr[data-picker="${b.dataset.tagsSave}"]`);
      const tags = Array.from(row.querySelectorAll('[data-tag]:checked')).map(el => el.dataset.tag);
      const locations = Array.from(row.querySelectorAll('[data-location]:checked')).map(el => el.dataset.location);
      await api('/api/admin/products/' + b.dataset.tagsSave, { method: 'PUT', body: JSON.stringify({ tags, locations }) });
      const btn = body.querySelector(`[data-tags="${b.dataset.tagsSave}"]`);
      if (btn) btn.textContent = `${t('tags')} (${tags.length})`;
      if (row) row.hidden = true;
      document.getElementById('prodMsg').innerHTML = `<div class="success">${esc(t('saved'))}</div>`;
    };
  });
  document.getElementById('addProductForm').onsubmit = async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    await api('/api/admin/products', { method: 'POST', body: JSON.stringify({
      provider_id: providerId, name: fd.get('name'),
      cpu: fd.get('cpu') ? Number(fd.get('cpu')) : null, ram_mb: fd.get('ram_gb') ? Math.round(Number(fd.get('ram_gb'))*1024) : null,
      price_month: fd.get('price_month') ? Number(fd.get('price_month')) : null,
      storage_gb: fd.get('storage_gb') ? Number(fd.get('storage_gb')) : null,
      traffic_gb: fd.get('traffic_tb') ? Math.round(Number(fd.get('traffic_tb'))*1000) : null,
      price_year: fd.get('price_year') ? Number(fd.get('price_year')) : null,
      ipv4: fd.get('ipv4') ? Number(fd.get('ipv4')) : 1, ipv6: fd.get('ipv6') ? Number(fd.get('ipv6')) : 0,
      port_speed: fd.get('port_speed') || null, virtualization: fd.get('virtualization') || null,
      cpu_model: fd.get('cpu_model') || null, arch: fd.get('arch') || null, disk_type: fd.get('disk_type') || null,
      locations: fd.get('location') ? [fd.get('location')] : [], promo_code: fd.get('promo_code') || null,
      buy_url: fd.get('buy_url') || null, source_url: fd.get('source_url') || null, stock: 'in',
    }) });
    route(true);
  };
  document.getElementById('stockCheckBtn').onclick = async () => {
    const r = await api('/api/admin/stock-check', { method: 'POST' });
    document.getElementById('stockCheckMsg').textContent =
      `${esc(t('stock'))}: ${r.checked} \u00b7 ${esc(t('saved'))}: ${r.changed} \u00b7 \uD83D\uDD14 ${r.notified}`;
    route(true);
  };
}

async function renderAdminSettings(body, initialSub) {
  const d = await api('/api/admin/settings');
  const s = d.settings || {};
  const val = (k) => esc(s[k] == null ? '' : String(s[k]));
  const secretVal = (k) => (s[k] === '********' ? '********' : '');
  let sub = ({ backup: 'site', account: 'login' })[initialSub] || (['site', 'notify', 'login', 'stats'].includes(initialSub) ? initialSub : 'site');
  const fmtMB = (b) => ((Number(b) || 0) / 1048576).toFixed(2) + ' MB';
  const fmtUptime = (sec) => {
    const t = Number(sec) || 0;
    if (t < 60) return t + ' ' + t('seconds');
    const h = Math.floor(t / 3600), m = Math.floor((t % 3600) / 60);
    return h > 0 ? h + 'h ' + m + 'm' : m + 'm';
  };
  const saveSettings = async (payload, msgEl) => {
    try {
      await api('/api/admin/settings', { method: 'PUT', body: JSON.stringify(payload) });
      state.config = null;
      msgEl.innerHTML = `<span class="success">${esc(t('saved'))}</span>`;
    } catch (err) {
      msgEl.innerHTML = `<span class="error">${esc(err.code || err.message)}</span>`;
    }
  };
  const render = async () => {
    const subs = [['site', 'siteSettings'], ['notify', 'notifySettings'], ['login', 'loginSettings'], ['stats', 'siteStats']];
    body.innerHTML = `<div class="admin-tabs sub-tabs">${subs.map(([k, label]) =>
      `<button data-sub="${k}" class="${sub === k ? 'active' : ''}">${esc(t(label))}</button>`).join('')}</div>
      <div id="settingsBody"></div>`;
    body.querySelectorAll('[data-sub]').forEach(b => { b.onclick = () => { sub = b.dataset.sub; render(); }; });
    const sb = document.getElementById('settingsBody');
    const renderBackupInto = (sb) => {
      sb.innerHTML = `<div class="panel"><h3>${esc(t('backupRestore'))}</h3><p class="muted">${esc(t('loading'))}</p></div>`;
      (async () => {
        try {
          const info = await api('/api/admin/system-info');
          sb.innerHTML = `<div class="panel"><h3>${esc(t('systemInfo'))}</h3>
            <table class="admin"><tbody>
              <tr><td>${esc(t('providers'))}</td><td>${info.providers ?? 0}</td></tr>
              <tr><td>${esc(t('products'))}</td><td>${info.products ?? 0}</td></tr>
              <tr><td>${esc(t('users'))}</td><td>${info.users ?? 0}</td></tr>
              <tr><td>${esc(t('subscriptions'))}</td><td>${info.subscriptions ?? 0}</td></tr>
              <tr><td>${esc(t('scrapeJobs'))}</td><td>${info.scrapeJobs ?? 0}</td></tr>
              <tr><td>${esc(t('dbSize'))}</td><td>${fmtMB(info.dbSizeBytes)}</td></tr>
              <tr><td>${esc(t('uptime'))}</td><td>${fmtUptime(info.uptimeSeconds)}</td></tr>
            </tbody></table>
            <div style="display:flex;gap:8px;margin-top:16px;flex-wrap:wrap;align-items:center">
              <button class="btn primary" id="dlBackupBtn">${esc(t('downloadBackup'))}</button>
              <span id="dlMsg"></span>
            </div>
            <h3 style="margin-top:24px">${esc(t('restoreBackup'))}</h3>
            <label>${esc(t('selectBackupFile'))}</label>
            <input id="restoreFile" type="file" accept=".db">
            <div style="display:flex;gap:8px;margin-top:12px;flex-wrap:wrap;align-items:center">
              <button class="btn danger" id="restoreBtn">${esc(t('restore'))}</button>
              <span id="restoreMsg"></span>
            </div>
          </div>`;
          document.getElementById('dlBackupBtn').onclick = async () => {
            const msg = document.getElementById('dlMsg');
            try {
              const res = await fetch('/api/admin/backup', { headers: { Authorization: 'Bearer ' + token() } });
              if (!res.ok) throw new Error('backup_failed');
              const blob = await res.blob();
              let name = 'nodeatlas-backup.db';
              const cd = res.headers.get('Content-Disposition') || '';
              const m = cd.match(/filename[^;=\n]*=(?:(\\?['"])(.*?)\1|([^;\n]*))/);
              if (m && (m[2] || m[3])) name = (m[2] || m[3]).trim();
              const url = URL.createObjectURL(blob);
              const a = document.createElement('a');
              a.href = url; a.download = name; a.click();
              setTimeout(() => URL.revokeObjectURL(url), 1000);
              msg.innerHTML = `<span class="success">${esc(t('saved'))}</span>`;
            } catch (err) {
              msg.innerHTML = `<span class="error">${esc(err.code || err.message || 'error')}</span>`;
            }
          };
          document.getElementById('restoreBtn').onclick = async () => {
            const msg = document.getElementById('restoreMsg');
            const file = document.getElementById('restoreFile').files[0];
            if (!file) { msg.innerHTML = `<span class="error">${esc(t('selectBackupFile'))}</span>`; return; }
            if (!confirm(t('restoreConfirm'))) return;
            const fd = new FormData();
            fd.append('backup', file);
            try {
              const res = await fetch('/api/admin/restore', { method: 'POST', headers: { Authorization: 'Bearer ' + token() }, body: fd });
              const data = await res.json().catch(() => ({}));
              if (!res.ok) throw new Error(data.error || 'restore_failed');
              msg.innerHTML = `<span class="success">${esc(t('restoreDone'))}</span>`;
            } catch (err) {
              msg.innerHTML = `<span class="error">${esc(err.code || err.message || 'error')}</span>`;
            }
          };
        } catch (err) {
          sb.innerHTML = `<div class="panel"><div class="error">${esc(err.code || err.message)}</div></div>`;
        }
      })();
    };
    const renderAccountInto = (sb) => {
      sb.innerHTML = `<div class="panel"><form id="passwordForm">
        <h3>${esc(t('changePassword'))}</h3>
        <label>${esc(t('currentPassword'))}</label>
        <input name="current_password" type="password" autocomplete="current-password">
        <label>${esc(t('newPassword'))}</label>
        <input name="new_password" type="password" autocomplete="new-password">
        <label>${esc(t('confirmPassword'))}</label>
        <input name="confirm_password" type="password" autocomplete="new-password">
        <label>${esc(t('verificationCode'))}</label>
        <div class="bind-code-row">
          <input name="code" type="text" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder="${esc(t('verificationCode'))}">
          <button class="btn" type="button" id="sendAdminPwCodeBtn">${esc(t('sendCode'))}</button>
        </div>
        <div id="adminPwCodeMsg"></div>
        ${state.user.is_admin ? `<p class="muted">${esc(t('adminNoCode'))}</p>` : ''}
        <button class="btn primary" type="submit" style="margin-top:16px">${esc(t('save'))}</button>
        <span id="pwMsg"></span>
      </form></div>`;
      document.getElementById('sendAdminPwCodeBtn').onclick = async () => {
        const msg = document.getElementById('adminPwCodeMsg');
        try {
          await api('/api/account/password/code', { method: 'POST', body: JSON.stringify({}) });
          msg.innerHTML = `<div class="success">${esc(t('changeCodeSent').replace('{email}', state.user.email))}</div>`;
        } catch (err) {
          msg.innerHTML = `<div class="error">${esc(errorText(err.code || err.message))}</div>`;
        }
      };
      document.getElementById('passwordForm').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        const msg = document.getElementById('pwMsg');
        const current = String(fd.get('current_password') || '');
        const next = String(fd.get('new_password') || '');
        const confirm = String(fd.get('confirm_password') || '');
        const code = String(fd.get('code') || '').trim();
        if (next.length < 8) { msg.innerHTML = `<span class="error">${esc(t('passwordTooShort'))}</span>`; return; }
        if (next !== confirm) { msg.innerHTML = `<span class="error">${esc(t('passwordMismatch'))}</span>`; return; }
        if (!code && !state.user.is_admin) { msg.innerHTML = `<span class="error">${esc(t('needChangeCode'))}</span>`; return; }
        try {
          await api('/api/admin/password', { method: 'POST', body: JSON.stringify({ current_password: current, new_password: next, confirm_password: confirm, code }) });
          e.target.reset();
          msg.innerHTML = `<span class="success">${esc(t('passwordChanged'))}</span>`;
        } catch (err) {
          const key = err.code === 'invalid_credentials' ? 'wrongCurrentPassword' : err.code === 'password_too_short' ? 'passwordTooShort' : err.code === 'password_mismatch' ? 'passwordMismatch' : null;
          msg.innerHTML = `<span class="error">${esc(key ? t(key) : errorText(err.code || err.message))}</span>`;
        }
      };
    };
    if (sub === 'site') {
      sb.innerHTML = `<div class="panel"><form id="siteForm">
        <h3>${esc(t('siteSettings'))}</h3>
        <label>${esc(t('siteName'))}</label>
        <input name="site_name" value="${esc(val('site_name') || 'NodeAtlas')}">
        <label>${esc(t('siteLogo'))}</label>
        <input name="site_logo" value="${esc(val('site_logo') || '/logo.png')}" placeholder="/logo.png">
        <p class="muted">${esc(t('siteLogoHint'))}</p>
        <label>站点名称大小（px）</label>
        <input name="site_name_size" type="number" min="10" max="80" value="${esc(val('site_name_size') || 28)}">
        <label>站点介绍（显示在关于页）</label>
        <textarea name="site_intro" rows="3" style="width:100%">${esc(val('site_intro') || '')}</textarea>
        <label>Logo 大小（px）</label>
        <input name="site_logo_size" type="number" min="10" max="80" value="${esc(val('site_logo_size') || 38)}">
        <label>${esc(t('timezone'))}</label>
        <select name="timezone" id="tzSelect"><option value="Asia/Shanghai">Asia/Shanghai</option><option value="Asia/Hong_Kong">Asia/Hong_Kong</option><option value="Asia/Taipei">Asia/Taipei</option><option value="Asia/Tokyo">Asia/Tokyo</option><option value="Asia/Singapore">Asia/Singapore</option><option value="Asia/Seoul">Asia/Seoul</option><option value="Europe/London">Europe/London</option><option value="Europe/Berlin">Europe/Berlin</option><option value="America/New_York">America/New_York</option><option value="America/Chicago">America/Chicago</option><option value="America/Denver">America/Denver</option><option value="America/Los_Angeles">America/Los_Angeles</option><option value="Australia/Sydney">Australia/Sydney</option><option value="UTC">UTC</option></select>
        <p class="muted">${esc(t('timezoneHint'))}</p>
        <label>${esc(t('stockInterval'))}</label>
        <input name="stock_check_interval_seconds" type="number" min="1" step="1" value="${Math.max(1, Math.round((s.stock_check_interval_seconds || 300) / 60))}">
        <p class="muted">${esc(t('recheckNote'))}</p>
        <label>全部商家卡片列数</label>
        <select name="providers_columns"><option value="4" ${Number(s.providers_columns) === 5 ? '' : 'selected'}>横排 4 列</option><option value="5" ${Number(s.providers_columns) === 5 ? 'selected' : ''}>横排 5 列</option></select>
        <label>快线间隔（秒，WHMCS 商家）</label>
        <input name="fast_stock_interval_seconds" type="number" min="15" step="1" value="${Math.max(15, Math.round(s.fast_stock_interval_seconds || 30))}">
        <p class="muted">快线只探 WHMCS 商家，慢线不再重复探它们。间隔太小容易触发商家限流，最低 15 秒，默认 30 秒。</p>
        <label style="display:flex;gap:8px;align-items:center;margin-top:14px"><input type="checkbox" name="show_rules_menu" style="width:auto" ${String(s.show_rules_menu) === 'true' ? 'checked' : ''}> 显示规则库菜单</label>
        <p class="muted">默认隐藏；开启后规则库出现在原位置（导航设置与抓取记录之间）。规则本身始终生效。</p>
        <h3 style="margin-top:18px">${esc(t('footerContact'))}</h3>
        <label>${esc(t('footerEmail'))}</label><input name="footer_email" type="email" value="${val('footer_email')}">
        <label>${esc(t('footerTelegram'))}</label><input name="footer_telegram" value="${val('footer_telegram')}" placeholder="@username">
        <label>联系 GitHub</label><input name="footer_github" value="${val('footer_github')}" placeholder="gugetang/NodeAtlas">
        <label>${esc(t('changelog'))}</label><textarea name="changelog" rows="5" style="width:100%" placeholder="2026-12-30 更新内容…">${esc(val('changelog') || '')}</textarea>
        <div class="form-actions"><span id="siteMsg"></span><button class="btn primary" type="submit">${esc(t('save'))}</button></div>
      </form></div>`;
      const tzSel = document.getElementById('tzSelect');
      if (tzSel && s.timezone) tzSel.value = s.timezone;
      document.getElementById('siteForm').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        await saveSettings({
          site_name: String(fd.get('site_name') || '').trim() || 'NodeAtlas',
          site_logo: String(fd.get('site_logo') || '').trim(),
          site_name_size: String(fd.get('site_name_size') || 28),
          site_logo_size: String(fd.get('site_logo_size') || 38),
          site_intro: String(fd.get('site_intro') || '').trim(),
          timezone: fd.get('timezone'),
          stock_check_interval_seconds: Math.max(60, Math.round(Number(fd.get('stock_check_interval_seconds') || 5) * 60)),
          fast_stock_interval_seconds: Math.max(15, Math.round(Number(fd.get('fast_stock_interval_seconds') || 30))),
          providers_columns: Number(fd.get('providers_columns') || 4),
          footer_email: fd.get('footer_email'),
          footer_telegram: fd.get('footer_telegram'),
          footer_github: String(fd.get('footer_github') || '').trim(),
          changelog: String(fd.get('changelog') || '').trim(),
          show_rules_menu: fd.get('show_rules_menu') === 'on' ? 'true' : 'false',
        }, document.getElementById('siteMsg'));
        state.config = null; await loadConfig();
        applySiteBrand();
      };
      // 横幅设置：已从独立管理页挪到这里，与站点设置统一管理。
      // 每条横幅 = 图片地址 + 可选标题 + 可选链接；可新增、可删除、
      // 可上移/下移；保存后首页轮播按列表顺序展示。空列表时回退到
      // 旧版 banner_slides 的内置 5 张图。
      sb.insertAdjacentHTML('beforeend', `<div class="panel" id="bannerPanel"></div>`);
      const bannerPanel = document.getElementById('bannerPanel');
      let bannerItems = Array.isArray(s.banner_items) && s.banner_items.length
        ? s.banner_items.filter(it => it && it.image).map(it => ({ image: String(it.image), title: String(it.title || ''), link: String(it.link || '') }))
        : (Array.isArray(s.banner_slides) && s.banner_slides.length ? s.banner_slides.map(Number) : [1, 2, 3, 4, 5])
          .map(n => ({ image: '/banner/banner' + n + '.jpg', title: '', link: '' }));
      let bannerEnabled = s.banner_enabled == null ? true : !!s.banner_enabled;
      let bannerAutoplay = s.banner_autoplay == null ? true : !!s.banner_autoplay;
      let bannerInterval = s.banner_interval_seconds == null ? 5 : Math.max(2, Math.min(60, Number(s.banner_interval_seconds) || 5));
      const readBannerRows = () => {
        bannerEnabled = !!document.getElementById('bannerEnabledCk').checked;
        bannerAutoplay = !!document.getElementById('bannerAutoplayCk').checked;
        bannerInterval = Math.max(2, Math.min(60, Number(document.getElementById('bannerIntervalIn').value) || 5));
        bannerPanel.querySelectorAll('[data-row]').forEach((rowEl) => {
          const i = Number(rowEl.dataset.row);
          const get = (f) => rowEl.querySelector(`[data-f="${f}"]`);
          if (get('image')) bannerItems[i].image = get('image').value.trim();
          if (get('title')) bannerItems[i].title = get('title').value.trim();
          if (get('link')) bannerItems[i].link = get('link').value.trim();
        });
      };
      const renderBanner = () => {
        bannerPanel.innerHTML = `<h3>${esc(t('bannerSettings'))}</h3>
        <label style="display:flex;gap:8px;align-items:center"><input id="bannerEnabledCk" type="checkbox" style="width:auto" ${bannerEnabled ? 'checked' : ''}> ${esc(t('enableBanner'))}</label>
        <label style="display:flex;gap:8px;align-items:center"><input id="bannerAutoplayCk" type="checkbox" style="width:auto" ${bannerAutoplay ? 'checked' : ''}> ${esc(t('autoplay'))}</label>
        <label>${esc(t('carouselInterval'))}</label>
        <input id="bannerIntervalIn" type="number" min="2" max="60" value="${bannerInterval}">
        <p class="muted">${esc(t('bannerEmptyHint'))}</p>
        <div id="bannerRows">${bannerItems.map((it, i) => `<div class="panel" data-row="${i}" style="margin-bottom:12px">
          <div style="display:flex;gap:12px;align-items:flex-start;flex-wrap:wrap">
            <img src="${esc(it.image)}" alt="" style="width:160px;height:70px;object-fit:cover;border-radius:8px" onerror="this.style.display='none'">
            <div style="flex:1;min-width:200px">
              <label>${esc(t('bannerImage'))}</label><input data-f="image" value="${esc(it.image)}" placeholder="/banner/banner1.jpg">
              <label>${esc(t('bannerTitle'))}</label><input data-f="title" value="${esc(it.title)}">
              <label>${esc(t('bannerLink'))}</label><input data-f="link" value="${esc(it.link)}" placeholder="https://">
            </div>
            <div style="display:flex;gap:4px;flex-direction:column">
              <button class="btn small" data-up="${i}" ${i === 0 ? 'disabled' : ''}>↑ ${esc(t('moveUp'))}</button>
              <button class="btn small" data-down="${i}" ${i === bannerItems.length - 1 ? 'disabled' : ''}>↓ ${esc(t('moveDown'))}</button>
              <button class="btn small danger" data-del="${i}">${esc(t('delete'))}</button>
            </div>
          </div>
        </div>`).join('')}</div>
        <div class="form-actions">
          <span id="bannerMsg"></span>
          <button class="btn" id="addBannerBtn">${esc(t('add'))} ${esc(t('slide'))}</button>
          <button class="btn primary" id="saveBannerBtn">${esc(t('save'))}</button>
        </div>`;
        bannerPanel.querySelectorAll('[data-up]').forEach(b => { b.onclick = () => { readBannerRows(); const i = Number(b.dataset.up); [bannerItems[i - 1], bannerItems[i]] = [bannerItems[i], bannerItems[i - 1]]; renderBanner(); }; });
        bannerPanel.querySelectorAll('[data-down]').forEach(b => { b.onclick = () => { readBannerRows(); const i = Number(b.dataset.down); [bannerItems[i + 1], bannerItems[i]] = [bannerItems[i], bannerItems[i + 1]]; renderBanner(); }; });
        bannerPanel.querySelectorAll('[data-del]').forEach(b => { b.onclick = () => { if (!confirm(t('confirmDelete'))) return; readBannerRows(); bannerItems.splice(Number(b.dataset.del), 1); renderBanner(); }; });
        document.getElementById('addBannerBtn').onclick = () => {
          readBannerRows();
          const used = new Set(bannerItems.map(it => it.image));
          const free = [1, 2, 3, 4, 5].find(n => !used.has('/banner/banner' + n + '.jpg')) || 1;
          bannerItems.push({ image: '/banner/banner' + free + '.jpg', title: '', link: '' });
          renderBanner();
        };
        document.getElementById('saveBannerBtn').onclick = async () => {
          readBannerRows();
          const items = bannerItems.filter(it => it.image);
          await saveSettings({
            banner_enabled: bannerEnabled, banner_autoplay: bannerAutoplay,
            banner_interval_seconds: bannerInterval, banner_items: items,
          }, document.getElementById('bannerMsg'));
          s.banner_items = items; s.banner_enabled = bannerEnabled;
          s.banner_autoplay = bannerAutoplay; s.banner_interval_seconds = bannerInterval;
          await loadConfig();
        };
      };
      renderBanner();
      // 推广链接：页脚推广区，名称+URL+排序+启停，可新增/编辑/删除。
      sb.insertAdjacentHTML('beforeend', `<div class="panel" id="promoPanel"></div>`);
      const promoPanel = document.getElementById('promoPanel');
      let promoItems = Array.isArray(s.promo_links)
        ? s.promo_links.filter(it => it && (it.name || it.url)).map(it => ({
          name: String(it.name || ''), url: String(it.url || ''),
          sort: Number(it.sort) || 0, enabled: it.enabled !== false,
        }))
        : [];
      const readPromoRows = () => {
        const rows = [...promoPanel.querySelectorAll('[data-prow]')];
        if (rows.length) {
          promoItems = rows.map((rowEl, idx) => {
            const get = (f) => rowEl.querySelector(`[data-f="${f}"]`);
            return {
              name: get('name') ? get('name').value.trim() : '',
              url: get('url') ? get('url').value.trim() : '',
              sort: idx + 1,
              enabled: get('enabled') ? !!get('enabled').checked : true,
            };
          });
        }
      };
      const renderPromo = () => {
        promoPanel.innerHTML = `<h3>${esc(t('promoLinks'))}</h3>
        <p class="muted">显示在网站页脚的推广区，拖动手柄排序；停用的不显示。URL 需以 http:// 或 https:// 开头，保存后自动抓取网站 logo。</p>
        <div id="promoRows">${promoItems.map((it, i) => `<div class="promo-row" data-prow="${i}" draggable="true">
            <span class="promo-drag" title="拖动排序" aria-label="拖动排序">⠿</span>
            <input data-f="name" value="${esc(it.name)}" placeholder="名称" aria-label="名称">
            <input data-f="url" value="${esc(it.url)}" placeholder="https://" aria-label="URL">
            <label class="promo-enabled"><input data-f="enabled" type="checkbox" ${it.enabled ? 'checked' : ''}> 启用</label>
            <button class="btn small danger" data-pdel="${i}">${esc(t('delete'))}</button>
          </div>`).join('') || '<p class="muted">暂无推广链接</p>'}</div>
        <div class="form-actions">
          <span id="promoMsg"></span>
          <button class="btn" id="addPromoBtn">${esc(t('add'))}推广链接</button>
          <button class="btn primary" id="savePromoBtn">${esc(t('save'))}</button>
        </div>`;
        let dragRow = null;
        promoPanel.querySelectorAll('.promo-row').forEach(rowEl => {
          rowEl.addEventListener('dragstart', (e) => { dragRow = rowEl; rowEl.classList.add('dragging'); e.dataTransfer.effectAllowed = 'move'; });
          rowEl.addEventListener('dragend', () => { rowEl.classList.remove('dragging'); dragRow = null; readPromoRows(); });
          rowEl.addEventListener('dragover', (e) => {
            e.preventDefault();
            if (!dragRow || dragRow === rowEl) return;
            const rect = rowEl.getBoundingClientRect();
            const after = e.clientY > rect.top + rect.height / 2;
            rowEl.parentNode.insertBefore(dragRow, after ? rowEl.nextSibling : rowEl);
          });
        });
        promoPanel.querySelectorAll('[data-pdel]').forEach(b => { b.onclick = () => { if (!confirm(t('confirmDelete'))) return; readPromoRows(); promoItems.splice(Number(b.dataset.pdel), 1); renderPromo(); }; });
        document.getElementById('addPromoBtn').onclick = () => {
          readPromoRows();
          promoItems.push({ name: '', url: '', sort: promoItems.length ? Math.max(...promoItems.map(x => x.sort)) + 1 : 1, enabled: true });
          renderPromo();
        };
        document.getElementById('savePromoBtn').onclick = async () => {
          readPromoRows();
          const items = promoItems.filter(it => it.name && /^https?:\/\//i.test(it.url));
          await saveSettings({ promo_links: items }, document.getElementById('promoMsg'));
          s.promo_links = items; promoItems = items.slice();
          state.config = null; await loadConfig(); renderFooter();
          renderPromo();
        };
      };
      renderPromo();
      const backupSlot = document.createElement('div');
      backupSlot.style.marginTop = '16px';
      sb.appendChild(backupSlot);
      renderBackupInto(backupSlot);
    } else if (sub === 'notify') {
      sb.innerHTML = `<div class="panel"><form id="notifyForm">
        <h3>${esc(t('notifySettings'))}</h3>
        <label>${esc(t('tgToken'))}</label>
        <input name="tg_bot_token" type="password" value="${secretVal('tg_bot_token')}" placeholder="123456:ABC...">
        <p class="muted">${esc(t('tgHint'))}</p>
        <h3 style="margin-top:18px">${esc(t('smtp'))}</h3>
        <div class="row"><div><label>${esc(t('smtpHost'))}</label><input name="smtp_host" value="${val('smtp_host')}"></div>
        <div><label>${esc(t('smtpPort'))}</label><input name="smtp_port" type="number" value="${val('smtp_port') || 587}"></div></div>
        <div class="row"><div><label>${esc(t('smtpUser'))}</label><input name="smtp_user" value="${val('smtp_user')}"></div>
        <div><label>${esc(t('smtpPass'))}</label><input name="smtp_pass" type="password" value="${secretVal('smtp_pass')}"></div></div>
        <div class="row"><div><label>${esc(t('smtpFrom'))}</label><input name="smtp_from" value="${val('smtp_from')}"></div>
        <div><label>${esc(t('smtpSecure'))}</label><select name="smtp_secure"><option value="false" ${String(s.smtp_secure) !== 'true' ? 'selected' : ''}>false</option><option value="true" ${String(s.smtp_secure) === 'true' ? 'selected' : ''}>true</option></select></div></div>
        <p class="muted">${esc(t('smtpHint'))}</p>
        <div class="form-actions"><span id="notifyMsg"></span><button class="btn primary" type="submit">${esc(t('save'))}</button></div>
      </form></div>`;
      document.getElementById('notifyForm').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        const payload = {};
        for (const [k, v] of fd.entries()) payload[k] = v;
        await saveSettings(payload, document.getElementById('notifyMsg'));
      };
      // LET 优惠推送：Token 由 LowEndTalk_Bot 后台生成提供，
      // 接收方（本站）填 LET 域名 + Token 即可；Bot 用
      // X-Ingest-Token 推到 /api/ingest/let。已保存的 Token
      // 不回显（******** 表示已设置）。
      const letEnvSet = !!s.let_ingest_token_env_set;
      sb.insertAdjacentHTML('beforeend', `<div class="panel" style="margin-top:16px">
        <h3>优惠推送 Webhook</h3>
        <p class="muted">Token 由发送方提供（如 LowEndTalk_Bot 后台「Token设置」添加），在这里填发送方域名和 Token，本站保持长连接，发送方提取到优惠后立即实时推送到「实时优惠」，发送方不用填本站地址，本站也不定时拉取。任何站带 Token 也可 POST /api/ingest/webhook 推送。</p>
        ${letEnvSet ? '<p class="muted">当前 Token 由服务器环境变量 LET_INGEST_TOKEN 锁定，优先级高于这里；在此保存/删除 Token 不会改变生效 Token，需改环境变量并重启容器。</p>' : ''}
        <label>发送方域名（如 LET）</label>
        <input id="letDomainInput" type="url" autocomplete="off" value="${val('let_domain')}" placeholder="https://let.kadi.eu.org">
        <label>Token</label>
        <input id="letTokenInput" type="password" autocomplete="off" value="${secretVal('let_ingest_token')}" placeholder="未设置（不接收）">
        ${s.let_pull_status ? `<p class="muted">实时推送状态：${esc(String(s.let_pull_status))}</p>` : ''}
        <div class="form-actions">
          <span id="letTokenMsg"></span>
          <button class="btn danger" type="button" id="letTokenDelBtn">${esc(t('delete'))}</button>
          <button class="btn primary" type="button" id="letTokenSaveBtn">${esc(t('save'))}</button>
        </div>
      </div>`);
      const letDomainInput = document.getElementById('letDomainInput');
      const letInput = document.getElementById('letTokenInput');
      const letMsg = document.getElementById('letTokenMsg');
      document.getElementById('letTokenSaveBtn').onclick = async () => {
        const domain = letDomainInput.value.trim().replace(/\/+$/, '');
        if (domain && !/^https?:\/\/[^\s/]+/i.test(domain)) {
          letMsg.innerHTML = '<span class="error">域名需以 http:// 或 https:// 开头</span>';
          return;
        }
        await saveSettings({ let_domain: domain, let_ingest_token: letInput.value.trim() }, letMsg);
        s.let_domain = domain;
        if (letInput.value.trim() && letInput.value.trim() !== '********') {
          s.let_ingest_token = '********';
          letInput.value = '********';
        }
      };
      document.getElementById('letTokenDelBtn').onclick = async () => {
        if (!confirm('删除后优惠推送将被拒绝，确定删除域名和 Token 吗？')) return;
        await saveSettings({ let_domain: '', let_ingest_token: '' }, letMsg);
        s.let_domain = '';
        s.let_ingest_token = '';
        letDomainInput.value = '';
        letInput.value = '';
      };
    } else if (sub === 'login') {
      sb.innerHTML = `<div class="panel"><form id="loginForm">
        <h3>${esc(t('loginSettings'))}</h3>
        <label>${esc(t('googleClientId'))}</label><input name="google_client_id" value="${val('google_client_id')}">
        <label>${esc(t('googleClientSecret'))}</label><input name="google_client_secret" type="password" value="${secretVal('google_client_secret')}">
        <h3 style="margin-top:18px">${esc(t('turnstile'))}</h3>
        <label>${esc(t('turnstileSiteKey'))}</label><input name="turnstile_site_key" value="${val('turnstile_site_key')}">
        <label>${esc(t('turnstileSecretKey'))}</label><input name="turnstile_secret_key" type="password" value="${secretVal('turnstile_secret_key')}">
        <div class="form-actions"><span id="loginMsg"></span><button class="btn primary" type="submit">${esc(t('save'))}</button></div>
      </form></div>`;
      document.getElementById('loginForm').onsubmit = async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        const payload = {};
        for (const [k, v] of fd.entries()) payload[k] = v;
        await saveSettings(payload, document.getElementById('loginMsg'));
      };
      const accountSlot = document.createElement('div');
      accountSlot.style.marginTop = '16px';
      sb.appendChild(accountSlot);
      renderAccountInto(accountSlot);
    } else if (sub === 'stats') {
      await renderAdminStats(sb);
    }
  };
  render();
}

async function renderAdminJobs(body) {
  const d = await api('/api/admin/scrape-jobs');
  body.innerHTML = `<div class="panel"><h3>${esc(t('adminJobs'))}</h3>
  ${d.items.length ? `<table class="admin"><thead><tr><th>${esc(t('url'))}</th><th>${esc(t('status'))}</th><th>${esc(t('products'))}</th><th>${esc(t('createdAt'))}</th><th>${esc(t('result'))}</th></tr></thead>
  <tbody>${d.items.map(j => {
    let singleMark = '';
    try { if (JSON.parse(j.result_json || '').single === true) singleMark = esc(t('scrapeModeSingle')) + ' · '; } catch (e) {}
    return `<tr><td class="mono">${esc(j.url)}</td><td>${esc(j.status)}</td><td>${j.products_found}</td>
  <td>${esc((j.created_at || '').replace('T', ' ').slice(0, 19))}</td><td class="mono">${singleMark}${esc((j.result_json || '').slice(0, 120))}</td></tr>`; }).join('')}</tbody></table>`
  : `<p class="muted">${esc(t('noJobs'))}</p>`}</div>`;
}

async function renderAdminStats(body) {
  const d = await api('/api/admin/stats');
  const byCountry = d.byCountry || [];
  const byDay = d.byDay || [];
  const recent = d.recent || [];
  const fmt = s => esc((s || '').replace('T', ' ').slice(0, 19));
  body.innerHTML = `<div class="panel"><h3>${esc(t('siteStats'))}</h3>
    <div class="stats">
      <div class="stat"><b>${d.total || 0}</b><span>${esc(t('totalVisits'))}</span></div>
      <div class="stat"><b>${d.unique || 0}</b><span>${esc(t('uniqueVisitors'))}</span></div>
      <div class="stat"><b>${d.today || 0}</b><span>${esc(t('todayVisits'))}</span></div>
    </div>
    <p class="muted">${esc(t('retentionNote'))}</p>
    <h3 style="margin-top:18px">${esc(t('byCountry'))}</h3>
    ${byCountry.length ? `<table class="admin"><thead><tr><th>${esc(t('byCountry'))}</th><th>${esc(t('totalVisits'))}</th></tr></thead>
    <tbody>${byCountry.map(c => `<tr><td>${esc(c.key)}</td><td>${c.count}</td></tr>`).join('')}</tbody></table>`
    : `<p class="muted">${esc(t('noVisits'))}</p>`}
    <h3 style="margin-top:18px">${esc(t('byDay'))}</h3>
    ${byDay.length ? `<table class="admin"><thead><tr><th>${esc(t('byDay'))}</th><th>${esc(t('totalVisits'))}</th></tr></thead>
    <tbody>${byDay.map(x => `<tr><td>${esc(x.key)}</td><td>${x.count}</td></tr>`).join('')}</tbody></table>`
    : `<p class="muted">${esc(t('noVisits'))}</p>`}
    <h3 style="margin-top:18px">${esc(t('recentVisits'))}</h3>
    ${recent.length ? `<table class="admin"><thead><tr><th>${esc(t('createdAt'))}</th><th>IP</th><th>${esc(t('byCountry'))}</th><th>${esc(t('url'))}</th><th>User-Agent</th></tr></thead>
    <tbody>${recent.map(v => `<tr><td>${fmt(v.created_at)}</td><td class="mono">${esc(v.ip)}</td><td>${esc(v.country)}</td><td class="mono">${esc(v.path)}</td><td class="mono">${esc((v.user_agent || '').slice(0, 60))}</td></tr>`).join('')}</tbody></table>`
    : `<p class="muted">${esc(t('noVisits'))}</p>`}
    <div style="margin-top:16px">
      <button class="btn danger" id="clearStatsBtn">${esc(t('clearStats'))}</button>
      <button class="btn" id="cleanExpiredBtn">${esc(t('cleanExpired'))}</button>
      <span id="statsMsg"></span>
    </div></div>`;
  document.getElementById('clearStatsBtn').onclick = async () => {
    if (!confirm(t('clearStatsConfirm'))) return;
    await api('/api/admin/stats/clear', { method: 'POST' });
    // 原地重绘统计（不用 route(true)：子页切换不写 hash，整页重载会跳回站点设置子页）。
    renderAdminStats(body);
  };
  document.getElementById('cleanExpiredBtn').onclick = async () => {
    if (!confirm(t('cleanExpiredConfirm'))) return;
    const r = await api('/api/admin/cleanup', { method: 'POST' });
    const msg = document.getElementById('statsMsg');
    if (msg) msg.textContent = t('cleaned') + ': visits ' + (r.visitsDeleted || 0) + ', sessions ' + (r.sessionsDeleted || 0) + ', jobs ' + (r.jobsDeleted || 0);
    setTimeout(() => route(true), 1500);
  };
}

async function renderAdminUsers(body) {
  const d = await api('/api/admin/users');
  renderList(d.items || []);
  function renderList(items) {
    body.innerHTML = `<div class="panel"><h3>${esc(t('userManagement'))}</h3>
      ${items.length ? `<table class="admin"><thead><tr><th>${esc(t('email'))}</th><th>${esc(t('name'))}</th><th>Telegram</th><th>${esc(t('isAdmin'))}</th><th>${esc(t('subCount'))}</th><th>${esc(t('registeredAt'))}</th><th></th></tr></thead>
      <tbody>${items.map(u => `<tr><td class="mono">${esc(u.email)}</td><td>${esc(u.name || '—')}</td><td>${esc(u.telegram_username || '—')}</td>
      <td>${u.is_admin ? esc(t('yes')) : esc(t('no'))}</td><td>${u.sub_count || 0}</td>
      <td>${esc((u.created_at || '').replace('T', ' ').slice(0, 19))}</td>
      <td><button class="btn" data-view="${u.id}">${esc(t('view'))}</button></td></tr>`).join('')}</tbody></table>`
      : `<p class="muted">${esc(t('noUsers'))}</p>`}</div>`;
    body.querySelectorAll('[data-view]').forEach(b => {
      b.onclick = () => showDetail(Number(b.dataset.view));
    });
  }
  async function showDetail(id) {
    const u = await api('/api/admin/users/' + id);
    const user = u.user || {};
    const subs = u.subscriptions || [];
    const notifs = u.notifications || [];
    body.innerHTML = `<div class="panel">
      <button class="btn" id="backBtn">← ${esc(t('backToList'))}</button>
      <h3 style="margin-top:12px">${esc(user.email || '')}</h3>
      <p class="muted">${esc(t('name'))}: ${esc(user.name || '—')} · Telegram: ${esc(user.telegram_username || '—')} · ${esc(t('isAdmin'))}: ${user.is_admin ? esc(t('yes')) : esc(t('no'))} · ${esc(t('registeredAt'))}: ${esc((user.created_at || '').replace('T', ' ').slice(0, 19))}</p>
      <h3 style="margin-top:18px">${esc(t('subscriptions'))}</h3>
      ${subs.length ? `<table class="admin"><thead><tr><th>${esc(t('products'))}</th><th>${esc(t('providers'))}</th><th>${esc(t('price'))}</th><th>${esc(t('stock'))}</th><th>${esc(t('createdAt'))}</th></tr></thead>
      <tbody>${subs.map(s => `<tr><td>${esc(s.product_name)}</td><td>${esc(s.provider_name)}</td><td>${s.price_month == null ? '—' : s.price_month}</td><td>${esc(s.stock || '—')}</td>
      <td>${esc((s.created_at || '').replace('T', ' ').slice(0, 19))}</td></tr>`).join('')}</tbody></table>`
      : `<p class="muted">${esc(t('noSubscriptions'))}</p>`}
      <h3 style="margin-top:18px">${esc(t('notifications'))}</h3>
      ${notifs.length ? `<table class="admin"><thead><tr><th>${esc(t('products'))}</th><th>${esc(t('channel'))}</th><th>${esc(t('status'))}</th><th>${esc(t('message'))}</th><th>${esc(t('createdAt'))}</th></tr></thead>
      <tbody>${notifs.map(n => `<tr><td>${esc(n.product_name)}</td><td>${esc(n.channel)}</td><td>${esc(t(n.status) || n.status)}</td><td class="mono">${esc((n.message || '').slice(0, 120))}</td>
      <td>${esc((n.created_at || '').replace('T', ' ').slice(0, 19))}</td></tr>`).join('')}</tbody></table>`
      : `<p class="muted">${esc(t('noNotifications'))}</p>`}
      <div style="margin-top:16px"><button class="btn danger" id="delUserBtn">${esc(t('deleteUser'))}</button> <span id="userMsg"></span></div>
    </div>`;
    document.getElementById('backBtn').onclick = async () => {
      const d2 = await api('/api/admin/users');
      renderList(d2.items || []);
    };
    document.getElementById('delUserBtn').onclick = async () => {
      if (!confirm(t('deleteUserConfirm'))) return;
      try {
        await api('/api/admin/users/' + id, { method: 'DELETE' });
        route(true);
      } catch (e) {
        alert(e.code || e.message);
      }
    };
  }
}

// ---------------- init ----------------
(async function init() {
  redirectLegacyHash();
  try { await loadConfig(); } catch (e) { console.error('config load failed', e); }
  bindProviderPopovers();
  route();
})();
