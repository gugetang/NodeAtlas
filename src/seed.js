// Seed catalog: real providers and products read from nodecompass.com
// on 2026-11-30 (homepage, /providers, /budget-vps, /premium-vps, /hot/vps).
// Prices and specs are copied from those listings. Fields the listings do
// not state (virtualization, CPU model, disk type, port speed, test IP) are
// left null unless the listing itself implies them (e.g. "KVM" in the name,
// "AMD EPYC" tag, port speed from the ranking page).
// Provider websites are the providers' real domains (verified reachable on
// 2026-11-30 except RealtoxMedia, which is best-effort); logos are the real
// logo URLs hosted on nodecompass.com. Everything is editable in Admin.
const { db } = require('./db');

const PROVIDERS = [
  { name: 'DediRock', slug: 'dedirock', website: 'https://dedirock.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/05/69f68bff4ae13.png',
    description: 'IDC, a U.S.-based company. Known for very low prices and frequent promos.',
    company: 'Atlas Cloud LLC', founded: 2024, rating: 0, premium: 1, verified: 1 },
  { name: 'RackNerd', slug: 'racknerd', website: 'https://racknerd.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/05/69f6b0a7d5532.png',
    description: '美国行业前五新势力老牌商家，低端行业排名第一，无论是价格优惠还是稳定性速度，综合性最好的一个商家。',
    company: 'RackNerd', founded: 2012, rating: 3.8, premium: 1, verified: 1 },
  { name: 'AlphaVPS', slug: 'alphavps', website: 'https://alphavps.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/09/f876e4ab14bc6e9504ac9efee2ace368.png',
    description: 'A well-established business with a great reputation that has been in operation for many years.',
    company: 'DA International Group Ltd', founded: 2013, rating: 0, premium: 0, verified: 1 },
  { name: 'ChicagoVPS', slug: 'chicagovps', website: 'https://chicagovps.net',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/09/3ef20d22c7b8dd3936f9cdb5c7ce7d49.png',
    description: '', company: 'HostPapa Inc', founded: 2009, rating: 0, premium: 0, verified: 1 },
  { name: 'CloudCone', slug: 'cloudcone', website: 'https://cloudcone.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/05/69f68c113caf8.png',
    description: '一家老牌美国企业，主要销售美国 MC 机房产品，由于 VPS 线路混合 CN，所以到达国内速度十分不错。使用十分稳定可靠，支持使用支付宝充值余额后购买套餐。',
    company: 'CloudCone LLC', founded: 2014, rating: 3.8, premium: 0, verified: 1 },
  { name: 'Colocrossing', slug: 'colocrossing', website: 'https://colocrossing.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/05/69f6a80820278.png',
    description: '美国最大最廉价机房服务商，超级老牌！但是产品性能不太好，价格目前市场最便宜。',
    company: 'HostPapa', founded: 2003, rating: 3.8, premium: 0, verified: 1 },
  { name: 'Datalix', slug: 'datalix', website: 'https://datalix.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/07/6a65caa636ad9.png',
    description: '', company: null, founded: 2022, rating: 0, premium: 0, verified: 1 },
  { name: 'DediOne', slug: 'dedione', website: 'https://dedione.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/08/6a73efc417a30.png',
    description: '', company: null, founded: 2017, rating: 0, premium: 0, verified: 1 },
  { name: 'DesiVPS', slug: 'desivps', website: 'https://desivps.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/05/6a0af26667838.png',
    description: 'A company based in India offering highly cost-effective VPS and server solutions.',
    company: 'DesiVPS LLC', founded: 2019, rating: 4.0, premium: 0, verified: 1 },
  { name: 'FlipperHost', slug: 'flipperhost', website: 'https://flipperhost.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/11/bc654402aeb2e59606f0ca7fdf2b7cbd.png',
    description: '', company: 'Invest Lion Company', founded: 2009, rating: 0, premium: 0, verified: 1 },
  { name: 'GoMami', slug: 'gomami', website: 'https://gomami.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/11/75e17c332b4c9290b5c08f16b2bb19d6.png',
    description: 'All data center VPS features: Premium routes for China\'s three major networks — China Telecom CN2 GIA, China Unicom and China Mobile.',
    company: 'GoMami Networks LLC', founded: 2026, rating: 0, premium: 0, verified: 1 },
  { name: 'HostCram', slug: 'hostcram', website: 'https://hostcram.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/05/6a06c1feb67b2.png',
    description: 'Established brand with a stellar reputation in the industry. Fast, stable, and high-performance!',
    company: 'HostCram LLC', founded: 2015, rating: 4.5, premium: 0, verified: 1 },
  { name: 'SmartHost', slug: 'smarthost', website: 'https://smarthost.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/08/6a7301a9c47c5.png',
    description: 'SmartHost LLC is a privately owned company based in Henderson Nevada, United States. Formed in 1998.',
    company: 'SmartHost LLC', founded: 1998, rating: 0, premium: 0, verified: 1 },
  { name: 'SmokyHosts', slug: 'smokyhosts', website: 'https://smokyhosts.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/11/a2f7a6e6bdf5b4dbf511f2a28c1a1ab9.png',
    description: '', company: 'Nish Knowledge Factory Initiated (OPC)', founded: 2004, rating: 0, premium: 0, verified: 1 },
  { name: '野草云', slug: 'yecaoyun', website: 'https://yecaoyun.com',
    logo_url: 'https://nodecompass.com/uploads/logos/2026/09/51f8293e7f6e4f2cb114ba680ef87bc5.png',
    description: '', company: null, founded: null, rating: 0, premium: 0, verified: 1 },
  { name: 'Soutarmc', slug: 'soutarmc', website: 'https://soutarmc.com',
    logo_url: null, description: '', company: null, founded: null, rating: 0, premium: 0, verified: 1 },
  { name: 'RealtoxMedia', slug: 'realtoxmedia', website: 'https://realtoxmedia.com',
    logo_url: null, description: '', company: null, founded: null, rating: 0, premium: 0, verified: 1 },
  { name: 'Others', slug: 'others', website: null,
    logo_url: null, description: 'Some uncategorized packages are listed here.',
    company: null, founded: null, rating: 0, premium: 0, verified: 1 },
];

// p: [name, providerSlug, cpu, ramMB, storageGB, trafficGB|null(unlimited),
//     ipv4, ipv6, locations[], priceMonth, priceYear, currency,
//     origPrice, origCurrency, origPeriod, stock, virt, cpuModel, diskType,
//     portSpeed, sourceUrl, tags[], featured, hotScore, daysAgo]
const PRODUCTS = [
  ['Special A4', 'dedirock', 1, 2048, 30, 2048, 1, 1, ['Los Angeles'], 1.07, 12.88, 'USD', null, null, null, 'unknown', null, null, null, '1Gbps', null, ['High Value'], 1, 950, 30],
  ['Yearly Promo Economy', 'dedirock', 1, 2048, 20, 2048, 1, 0, ['Los Angeles', 'New York'], 1.49, 17.88, 'USD', null, null, null, 'unknown', null, null, null, '1Gbps', null, [], 1, 100, 32],
  ['High-RAM VPS NY A1', 'dedirock', 1, 8192, 20, 2048, 1, 0, ['New York'], 2.07, 24.88, 'USD', null, null, null, 'unknown', null, null, null, '1Gbps', null, ['High Value'], 1, 350, 31],
  ['2GB KVM Special', 'racknerd', 2, 2048, 35, 5120, 1, 0, ['Chicago', 'Los Angeles', 'New York', 'San Jose', 'Seattle'], 3.00, 35.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 1, 900, 40],
  ['4GB KVM Special', 'racknerd', 3, 4096, 60, 7168, 1, 0, ['Chicago', 'Los Angeles', 'New York', 'San Jose', 'Seattle'], 5.00, 59.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 600, 41],
  ['1GB KVM Special', 'racknerd', 1, 1024, 20, 3072, 1, 0, ['Chicago', 'Los Angeles', 'New York', 'San Jose', 'Seattle'], 1.83, 21.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 200, 42],
  ['HK-Intel-MF-2C4G', 'yecaoyun', 2, 4096, 50, 700, 1, 1, ['Hong Kong'], 3.10, 37.15, 'USD', 248, 'CNY', 'year', 'in', null, 'Intel', null, '200Mbps', null, [], 1, 850, 35],
  ['HK-Intel-MF-4C8G', 'yecaoyun', 4, 8192, 90, 800, 1, 1, ['Hong Kong'], 4.84, 58.13, 'USD', 388, 'CNY', 'year', 'in', null, 'Intel', null, '200Mbps', null, [], 1, 550, 36],
  ['HK-Intel-MF-2C1G', 'yecaoyun', 2, 1024, 10, 500, 1, 1, ['Hong Kong'], 1.47, 17.68, 'USD', 118, 'CNY', 'year', 'in', null, 'Intel', null, '200Mbps', 'https://nodecompass.com/product/76', [], 0, 150, 37],
  ['HK-Intel-MF-2C2G', 'yecaoyun', 2, 2048, 30, 600, 1, 1, ['Hong Kong'], 1.72, 20.67, 'USD', 138, 'CNY', 'year', 'in', null, 'Intel', null, '200Mbps', 'https://nodecompass.com/product/77', [], 0, 120, 38],
  ['Flipper KVM8GB', 'flipperhost', 7, 8192, 150, 20480, 1, 0, ['Los Angeles', 'New York'], 8.33, 99.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 90, 2],
  ['Flipper KVM6GB', 'flipperhost', 5, 6144, 100, 12288, 1, 0, ['Los Angeles', 'New York'], 6.67, 79.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 85, 3],
  ['Flipper KVM5GB', 'flipperhost', 4, 5120, 75, 10240, 1, 0, ['Los Angeles', 'New York'], 5.83, 69.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 80, 4],
  ['Flipper KVM4GB', 'flipperhost', 3, 4096, 60, 8192, 1, 0, ['Los Angeles', 'New York'], 5.00, 59.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 75, 5],
  ['Flipper KVM3GB', 'flipperhost', 2, 3072, 45, 7168, 1, 0, ['Los Angeles', 'New York'], 3.33, 39.99, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 70, 6],
  ['Flipper KVM2GB', 'flipperhost', 2, 2048, 35, 5120, 1, 0, ['Los Angeles', 'New York'], 2.49, 29.90, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, [], 0, 65, 7],
  ['Standard storage VPS', 'smokyhosts', 1, 1024, 1024, 10240, 1, 0, ['New York'], 3.00, 35.95, 'USD', null, null, null, 'in', null, null, null, null, null, ['Storage VPS'], 0, 60, 8],
  ['5020 VPS', 'smokyhosts', 4, 8192, 80, 2048, 1, 0, ['Los Angeles'], 4.18, 50.20, 'USD', null, null, null, 'in', null, null, null, null, null, [], 0, 55, 9],
  ['4020 VPS', 'smokyhosts', 2, 4096, 40, 1024, 1, 0, ['Los Angeles'], 3.35, 40.20, 'USD', null, null, null, 'in', null, null, null, null, null, [], 0, 50, 10],
  ['2020 VPS', 'smokyhosts', 1, 1024, 10, 1024, 1, 0, ['Los Angeles'], 1.68, 20.20, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/116', [], 0, 45, 11],
  ['768MB Black Friday KVM VPS', 'chicagovps', 1, 768, 15, 20480, 1, 0, ['New York'], 0.75, 9.00, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', 'https://nodecompass.com/product/71', [], 0, 750, 45],
  ['2GB Black Friday KVM VPS', 'chicagovps', 1, 2048, 30, 20480, 1, 0, ['New York'], 1.08, 13.00, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', 'https://nodecompass.com/product/72', ['Windows'], 0, 450, 46],
  ['4GB Black Friday KVM VPS', 'chicagovps', 3, 4096, 80, 20480, 1, 0, ['New York'], 2.17, 26.00, 'USD', null, null, null, 'in', 'KVM', null, null, '1Gbps', null, ['Windows'], 0, 100, 47],
  ['Xmas-1GB', 'desivps', 1, 1024, 15, 3072, 1, 0, ['San Jose'], 0.97, 11.60, 'USD', null, null, null, 'in', null, null, null, '10Gbps', 'https://nodecompass.com/product/19', [], 0, 500, 48],
  ['Ryzen 765 MB', 'desivps', 1, 765, 8, 1024, 1, 0, ['San Jose'], 0.99, 11.90, 'USD', null, null, null, 'in', null, 'AMD Ryzen', null, null, 'https://nodecompass.com/product/14', [], 0, 95, 49],
  ['Ryzen 1.5 GB', 'desivps', 1, 1536, 15, 2048, 1, 0, ['San Jose'], 1.58, 18.90, 'USD', null, null, null, 'in', null, 'AMD Ryzen', null, null, 'https://nodecompass.com/product/15', [], 0, 90, 50],
  ['Storage-128G-y', 'alphavps', 1, 512, 128, 500, 1, 1, ['Sofia'], 1.37, 16.42, 'USD', 15, 'EUR', 'year', 'in', null, null, null, null, 'https://nodecompass.com/product/53', ['Storage VPS'], 0, 110, 51],
  ['2H2G', 'alphavps', 2, 2048, 15, 1024, 1, 1, ['Los Angeles', 'Sofia'], 1.82, 21.78, 'USD', 19.90, 'EUR', 'year', 'in', null, null, null, null, null, [], 0, 105, 52],
  ['Black Friday 2025', 'smarthost', 1, 1024, 10, 1024, 1, 1, ['Amsterdam', 'Frankfurt', 'New York', 'Singapore', 'Sydney', 'Tokyo', 'Worcestershire'], 1.58, 19.00, 'USD', null, null, null, 'in', null, null, null, '1Gbps', 'https://nodecompass.com/product/81', [], 0, 800, 53],
  ['CMIN2/9929-1C1G-Annual', 'dedione', 1, 1024, 10, 500, 1, 2, ['Los Angeles'], 2.50, 29.99, 'USD', null, null, null, 'in', null, null, null, '200Mbps', 'https://nodecompass.com/product/64', ['9929 CMIN2'], 0, 650, 54],
  ['Premium CN 1C1G-Annual', 'dedione', 1, 1024, 10, 500, 1, 2, ['Los Angeles'], 4.92, 59.00, 'USD', null, null, null, 'in', null, null, null, '200Mbps', 'https://nodecompass.com/product/61', ['Premium CN'], 0, 130, 55],
  ['CMIN2/9929-2C2G-Annual', 'dedione', 2, 2048, 20, 2048, 1, 2, ['Los Angeles'], 5.00, 59.99, 'USD', null, null, null, 'in', null, null, null, '200Mbps', 'https://nodecompass.com/product/65', ['9929 CMIN2'], 0, 125, 56],
  ['CMIN2/9929-3C3G-Annual', 'dedione', 3, 3072, 30, 1536, 1, 2, ['Los Angeles'], 7.50, 89.99, 'USD', null, null, null, 'in', null, null, null, '200Mbps', 'https://nodecompass.com/product/66', ['9929 CMIN2'], 0, 120, 57],
  ['Premium CN 2C2G-Annual', 'dedione', 2, 2048, 20, 1024, 1, 2, ['Los Angeles'], 9.83, 118.00, 'USD', null, null, null, 'in', null, null, null, '200Mbps', 'https://nodecompass.com/product/62', ['Premium CN'], 0, 115, 58],
  ['Premium CN 3C3G-Annual', 'dedione', 3, 3072, 30, 1536, 1, 2, ['Los Angeles'], 14.75, 177.00, 'USD', null, null, null, 'in', null, null, null, '200Mbps', 'https://nodecompass.com/product/63', ['Premium CN'], 0, 110, 59],
  ['FRA.Pulse.Nano', 'gomami', 2, 2048, 40, 1024, 1, 0, ['Frankfurt'], 29.00, null, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/114', ['Premium CN'], 0, 60, 12],
  ['LAX.Pulse.Nano', 'gomami', 2, 2048, 40, 1024, 1, 0, ['Los Angeles'], 29.00, null, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/105', ['Premium CN'], 0, 58, 13],
  ['HKG.Pulse.Nano', 'gomami', 2, 2048, 40, 500, 1, 0, ['Hong Kong'], 49.00, null, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/112', ['Premium CN'], 0, 56, 14],
  ['FRA.Pulse.Mini', 'gomami', 2, 4096, 60, 2048, 1, 0, ['Frankfurt'], 59.00, null, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/115', ['Premium CN'], 0, 54, 15],
  ['HKG.Pulse.Mini', 'gomami', 2, 4096, 60, 1024, 1, 0, ['Hong Kong'], 59.00, null, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/113', ['Premium CN'], 0, 52, 16],
  ['LAX.Pulse.Mini', 'gomami', 2, 4096, 60, 2048, 1, 0, ['Los Angeles'], 59.00, null, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/106', ['Premium CN'], 0, 50, 17],
  ['LAX.Pulse.Air', 'gomami', 4, 8192, 80, 1024, 1, 0, ['Los Angeles'], 129.00, null, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/107', ['Premium CN'], 0, 48, 18],
  ['JPN.Pulse.Nano', 'gomami', 2, 2048, 40, 500, 1, 0, ['Tokyo'], 29.00, null, 'USD', null, null, null, 'out', null, null, null, null, 'https://nodecompass.com/product/110', ['Premium CN'], 0, 40, 19],
  ['SIN.Pulse.Nano', 'gomami', 2, 2048, 40, 500, 1, 0, ['Singapore'], 29.00, null, 'USD', null, null, null, 'out', null, null, null, null, 'https://nodecompass.com/product/108', ['Premium CN'], 0, 38, 20],
  ['JPN.Pulse.Mini', 'gomami', 2, 4096, 60, 1024, 1, 0, ['Tokyo'], 49.00, null, 'USD', null, null, null, 'out', null, null, null, null, 'https://nodecompass.com/product/111', ['Premium CN'], 0, 36, 21],
  ['SIN.Pulse.Mini', 'gomami', 2, 4096, 60, 1024, 1, 0, ['Singapore'], 49.00, null, 'USD', null, null, null, 'out', null, null, null, null, 'https://nodecompass.com/product/109', ['Premium CN'], 0, 34, 22],
  ['SYD Knight VPS', 'soutarmc', 1, 1024, 10, 1024, 1, 0, ['Sydney'], 1.25, 15.00, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/102', [], 0, 40, 60],
  ['Knight VPS', 'soutarmc', 1, 1024, 0, 1024, 1, 0, ['New York'], 1.25, 15.00, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/99', [], 0, 38, 61],
  ['SYD Baron VPS', 'soutarmc', 1, 2048, 15, 1024, 1, 0, ['Sydney'], 1.75, 21.00, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/103', [], 0, 36, 62],
  ['Baron VPS', 'soutarmc', 1, 2048, 15, 1024, 1, 0, ['New York'], 1.75, 21.00, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/100', [], 0, 34, 63],
  ['SYD Earl VPS', 'soutarmc', 2, 2048, 20, 1024, 1, 0, ['Sydney'], 2.50, 30.00, 'USD', null, null, null, 'in', null, null, null, null, null, [], 0, 32, 64],
  ['Earl VPS', 'soutarmc', 2, 2048, 20, 2048, 1, 0, ['New York'], 2.50, 30.00, 'USD', null, null, null, 'in', null, null, null, null, null, [], 0, 30, 65],
  ['Special 1', 'realtoxmedia', 1, 1024, 25, 2048, 1, 1, ['Dusseldorf'], 0.91, 10.95, 'USD', 10, 'EUR', 'year', 'in', null, null, null, null, 'https://nodecompass.com/product/93', [], 0, 100, 66],
  ['Special 2', 'realtoxmedia', 1, 6144, 50, 10240, 1, 1, ['Dusseldorf'], 2.74, 32.84, 'USD', 30, 'EUR', 'year', 'in', null, null, null, null, null, [], 0, 90, 67],
  ['LayerOne Nano', 'others', 1, 1024, 20, 1024, 1, 1, ['Tampa'], 1.13, 13.61, 'USD', null, null, null, 'in', null, null, null, null, 'https://nodecompass.com/product/46', [], 0, 88, 68],
  ['MSK-0', 'others', 1, 768, 10, 5120, 1, 0, ['Moscow'], 1.14, null, 'USD', 94, 'RUB', 'month', 'in', null, null, null, null, 'https://nodecompass.com/product/98', [], 0, 86, 69],
  ['1GB Value VPS BF Special', 'others', 1, 1024, 15, 1024, 1, 1, ['Detroit'], 1.42, 17.00, 'USD', null, null, null, 'in', null, 'AMD EPYC', null, null, 'https://nodecompass.com/product/83', ['AMD EPYC'], 0, 84, 70],
  ['Virtual-1', 'others', 1, 4096, 25, 1024, 1, 1, ['Frankfurt'], 1.67, 20.00, 'USD', null, null, null, 'in', null, 'AMD EPYC', null, null, 'https://nodecompass.com/product/60', ['AMD EPYC', 'Caution'], 0, 82, 71],
  ['Gigabit KVM VPS1', 'others', 1, 1024, 10, 1024, 1, 1, ['Dallas', 'Los Angeles', 'Miami', 'New York', 'Portland', 'Salt Lake'], 1.75, 21.00, 'USD', null, null, null, 'in', 'KVM', null, null, null, 'https://nodecompass.com/product/75', [], 0, 80, 72],
  ['1GB Ryzen 7950X VPS BF Special', 'others', 1, 1024, 15, 1024, 1, 1, ['Detroit'], 2.83, 34.00, 'USD', null, null, null, 'in', null, 'AMD Ryzen 7950X', null, null, null, ['AMD EPYC'], 0, 78, 73],
  ['LNX-YEARLY-PRO-KVM', 'others', 4, 4096, 80, null, 1, 1, ['Amsterdam'], 2.92, 34.99, 'USD', null, null, null, 'in', 'KVM', null, null, null, null, ['Unlimited'], 0, 76, 74],
];

function slugify(s) {
  return String(s).toLowerCase().replace(/[^a-z0-9\u4e00-\u9fa5]+/g, '-').replace(/^-+|-+$/g, '') || 'product';
}

function seed() {
  const count = db.prepare('SELECT COUNT(*) c FROM providers').get().c;
  if (count > 0) return { providers: 0, products: 0, skipped: true };
  const insP = db.prepare(`INSERT INTO providers
    (name, slug, website, logo_url, description, company, founded, rating, premium, verified, telegram, region, is_default)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`);
  const pids = {};
  for (const p of PROVIDERS) {
    const r = insP.run(p.name, p.slug, p.website, p.logo_url, p.description,
      p.company, p.founded, p.rating, p.premium, p.verified, null, null, 1);
    pids[p.slug] = Number(r.lastInsertRowid);
  }
  const insPr = db.prepare(`INSERT INTO products
    (provider_id, name, slug, cpu, ram_mb, storage_gb, traffic_gb, traffic_unlimited,
     ipv4, ipv6, locations, price_month, price_year, currency,
     original_price, original_currency, original_period, stock,
     virtualization, cpu_model, disk_type, port_speed, source_url, tags,
     featured, hot_score, created_at)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now', ?))`);
  let n = 0;
  for (const row of PRODUCTS) {
    const [name, pslug, cpu, ram, storage, traffic, ipv4, ipv6, locs, pm, py, cur,
      op, oc, oper, stock, virt, cpuModel, disk, port, src, tags, feat, hot, daysAgo] = row;
    insPr.run(pids[pslug], name, slugify(name) + '-' + (n + 1), cpu, ram, storage,
      traffic, traffic === null ? 1 : 0, ipv4, ipv6, JSON.stringify(locs),
      pm, py, cur, op, oc, oper, stock, virt, cpuModel, disk, port, src,
      JSON.stringify(tags), feat, hot, `-${daysAgo} days`);
    n++;
  }
  return { providers: PROVIDERS.length, products: n, skipped: false };
}

module.exports = { seed, PROVIDERS, PRODUCTS };
