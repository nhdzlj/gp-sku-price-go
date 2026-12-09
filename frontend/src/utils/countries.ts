export interface CountryMeta {
  code: string
  zh: string
  currency: string
}

const COUNTRY_MAP: Record<string, CountryMeta> = {
  // 北美 / 大洋洲
  US: { code: 'US', zh: '美国', currency: 'USD' },
  CA: { code: 'CA', zh: '加拿大', currency: 'CAD' },
  AU: { code: 'AU', zh: '澳大利亚', currency: 'AUD' },
  NZ: { code: 'NZ', zh: '新西兰', currency: 'NZD' },
  FJ: { code: 'FJ', zh: '斐济', currency: 'FJD' },
  PG: { code: 'PG', zh: '巴布亚新几内亚', currency: 'PGK' },

  // 东亚 / 东南亚 / 南亚 / 中亚
  CN: { code: 'CN', zh: '中国大陆', currency: 'CNY' },
  HK: { code: 'HK', zh: '中国香港', currency: 'HKD' },
  MO: { code: 'MO', zh: '中国澳门', currency: 'MOP' },
  TW: { code: 'TW', zh: '中国台湾', currency: 'TWD' },
  JP: { code: 'JP', zh: '日本', currency: 'JPY' },
  KR: { code: 'KR', zh: '韩国', currency: 'KRW' },
  MN: { code: 'MN', zh: '蒙古', currency: 'MNT' },
  SG: { code: 'SG', zh: '新加坡', currency: 'SGD' },
  MY: { code: 'MY', zh: '马来西亚', currency: 'MYR' },
  TH: { code: 'TH', zh: '泰国', currency: 'THB' },
  VN: { code: 'VN', zh: '越南', currency: 'VND' },
  ID: { code: 'ID', zh: '印度尼西亚', currency: 'IDR' },
  PH: { code: 'PH', zh: '菲律宾', currency: 'PHP' },
  MM: { code: 'MM', zh: '缅甸', currency: 'MMK' },
  KH: { code: 'KH', zh: '柬埔寨', currency: 'KHR' },
  LA: { code: 'LA', zh: '老挝', currency: 'LAK' },
  BN: { code: 'BN', zh: '文莱', currency: 'BND' },
  IN: { code: 'IN', zh: '印度', currency: 'INR' },
  PK: { code: 'PK', zh: '巴基斯坦', currency: 'PKR' },
  BD: { code: 'BD', zh: '孟加拉国', currency: 'BDT' },
  LK: { code: 'LK', zh: '斯里兰卡', currency: 'LKR' },
  NP: { code: 'NP', zh: '尼泊尔', currency: 'NPR' },
  MV: { code: 'MV', zh: '马尔代夫', currency: 'MVR' },
  KZ: { code: 'KZ', zh: '哈萨克斯坦', currency: 'KZT' },
  UZ: { code: 'UZ', zh: '乌兹别克斯坦', currency: 'UZS' },
  KG: { code: 'KG', zh: '吉尔吉斯斯坦', currency: 'KGS' },
  TJ: { code: 'TJ', zh: '塔吉克斯坦', currency: 'TJS' },
  TM: { code: 'TM', zh: '土库曼斯坦', currency: 'TMT' },
  AZ: { code: 'AZ', zh: '阿塞拜疆', currency: 'AZN' },
  AM: { code: 'AM', zh: '亚美尼亚', currency: 'AMD' },
  GE: { code: 'GE', zh: '格鲁吉亚', currency: 'GEL' },

  // 拉丁美洲 / 加勒比
  BR: { code: 'BR', zh: '巴西', currency: 'BRL' },
  MX: { code: 'MX', zh: '墨西哥', currency: 'MXN' },
  AR: { code: 'AR', zh: '阿根廷', currency: 'ARS' },
  CL: { code: 'CL', zh: '智利', currency: 'CLP' },
  CO: { code: 'CO', zh: '哥伦比亚', currency: 'COP' },
  PE: { code: 'PE', zh: '秘鲁', currency: 'PEN' },
  BO: { code: 'BO', zh: '玻利维亚', currency: 'BOB' },
  PY: { code: 'PY', zh: '巴拉圭', currency: 'PYG' },
  UY: { code: 'UY', zh: '乌拉圭', currency: 'UYU' },
  EC: { code: 'EC', zh: '厄瓜多尔', currency: 'USD' },
  VE: { code: 'VE', zh: '委内瑞拉', currency: 'VES' },
  CR: { code: 'CR', zh: '哥斯达黎加', currency: 'CRC' },
  PA: { code: 'PA', zh: '巴拿马', currency: 'PAB' },
  DO: { code: 'DO', zh: '多米尼加', currency: 'DOP' },
  GT: { code: 'GT', zh: '危地马拉', currency: 'GTQ' },
  HN: { code: 'HN', zh: '洪都拉斯', currency: 'HNL' },
  SV: { code: 'SV', zh: '萨尔瓦多', currency: 'USD' },
  NI: { code: 'NI', zh: '尼加拉瓜', currency: 'NIO' },
  JM: { code: 'JM', zh: '牙买加', currency: 'JMD' },
  TT: { code: 'TT', zh: '特立尼达和多巴哥', currency: 'TTD' },

  // 欧洲
  GB: { code: 'GB', zh: '英国', currency: 'GBP' },
  DE: { code: 'DE', zh: '德国', currency: 'EUR' },
  FR: { code: 'FR', zh: '法国', currency: 'EUR' },
  IT: { code: 'IT', zh: '意大利', currency: 'EUR' },
  ES: { code: 'ES', zh: '西班牙', currency: 'EUR' },
  PT: { code: 'PT', zh: '葡萄牙', currency: 'EUR' },
  NL: { code: 'NL', zh: '荷兰', currency: 'EUR' },
  BE: { code: 'BE', zh: '比利时', currency: 'EUR' },
  AT: { code: 'AT', zh: '奥地利', currency: 'EUR' },
  IE: { code: 'IE', zh: '爱尔兰', currency: 'EUR' },
  FI: { code: 'FI', zh: '芬兰', currency: 'EUR' },
  GR: { code: 'GR', zh: '希腊', currency: 'EUR' },
  LU: { code: 'LU', zh: '卢森堡', currency: 'EUR' },
  MT: { code: 'MT', zh: '马耳他', currency: 'EUR' },
  CY: { code: 'CY', zh: '塞浦路斯', currency: 'EUR' },
  SK: { code: 'SK', zh: '斯洛伐克', currency: 'EUR' },
  SI: { code: 'SI', zh: '斯洛文尼亚', currency: 'EUR' },
  HR: { code: 'HR', zh: '克罗地亚', currency: 'EUR' },
  EE: { code: 'EE', zh: '爱沙尼亚', currency: 'EUR' },
  LV: { code: 'LV', zh: '拉脱维亚', currency: 'EUR' },
  LT: { code: 'LT', zh: '立陶宛', currency: 'EUR' },
  CH: { code: 'CH', zh: '瑞士', currency: 'CHF' },
  SE: { code: 'SE', zh: '瑞典', currency: 'SEK' },
  NO: { code: 'NO', zh: '挪威', currency: 'NOK' },
  DK: { code: 'DK', zh: '丹麦', currency: 'DKK' },
  IS: { code: 'IS', zh: '冰岛', currency: 'ISK' },
  PL: { code: 'PL', zh: '波兰', currency: 'PLN' },
  CZ: { code: 'CZ', zh: '捷克', currency: 'CZK' },
  HU: { code: 'HU', zh: '匈牙利', currency: 'HUF' },
  RO: { code: 'RO', zh: '罗马尼亚', currency: 'RON' },
  BG: { code: 'BG', zh: '保加利亚', currency: 'BGN' },
  RS: { code: 'RS', zh: '塞尔维亚', currency: 'RSD' },
  BA: { code: 'BA', zh: '波黑', currency: 'BAM' },
  MK: { code: 'MK', zh: '北马其顿', currency: 'MKD' },
  AL: { code: 'AL', zh: '阿尔巴尼亚', currency: 'ALL' },
  MD: { code: 'MD', zh: '摩尔多瓦', currency: 'MDL' },
  UA: { code: 'UA', zh: '乌克兰', currency: 'UAH' },
  BY: { code: 'BY', zh: '白俄罗斯', currency: 'BYN' },
  RU: { code: 'RU', zh: '俄罗斯', currency: 'RUB' },
  TR: { code: 'TR', zh: '土耳其', currency: 'TRY' },

  // 中东
  IL: { code: 'IL', zh: '以色列', currency: 'ILS' },
  IQ: { code: 'IQ', zh: '伊拉克', currency: 'IQD' },
  SA: { code: 'SA', zh: '沙特阿拉伯', currency: 'SAR' },
  AE: { code: 'AE', zh: '阿联酋', currency: 'AED' },
  QA: { code: 'QA', zh: '卡塔尔', currency: 'QAR' },
  KW: { code: 'KW', zh: '科威特', currency: 'KWD' },
  BH: { code: 'BH', zh: '巴林', currency: 'BHD' },
  OM: { code: 'OM', zh: '阿曼', currency: 'OMR' },
  JO: { code: 'JO', zh: '约旦', currency: 'JOD' },
  LB: { code: 'LB', zh: '黎巴嫩', currency: 'LBP' },
  YE: { code: 'YE', zh: '也门', currency: 'YER' },

  // 非洲
  EG: { code: 'EG', zh: '埃及', currency: 'EGP' },
  DZ: { code: 'DZ', zh: '阿尔及利亚', currency: 'DZD' },
  DAZ: { code: 'DAZ', zh: '阿尔及利亚', currency: 'DZD' },
  MA: { code: 'MA', zh: '摩洛哥', currency: 'MAD' },
  TN: { code: 'TN', zh: '突尼斯', currency: 'TND' },
  LY: { code: 'LY', zh: '利比亚', currency: 'LYD' },
  SD: { code: 'SD', zh: '苏丹', currency: 'SDG' },
  ZA: { code: 'ZA', zh: '南非', currency: 'ZAR' },
  NG: { code: 'NG', zh: '尼日利亚', currency: 'NGN' },
  KE: { code: 'KE', zh: '肯尼亚', currency: 'KES' },
  TZ: { code: 'TZ', zh: '坦桑尼亚', currency: 'TZS' },
  UG: { code: 'UG', zh: '乌干达', currency: 'UGX' },
  RW: { code: 'RW', zh: '卢旺达', currency: 'RWF' },
  ET: { code: 'ET', zh: '埃塞俄比亚', currency: 'ETB' },
  GH: { code: 'GH', zh: '加纳', currency: 'GHS' },
  CI: { code: 'CI', zh: '科特迪瓦', currency: 'XOF' },
  SN: { code: 'SN', zh: '塞内加尔', currency: 'XOF' },
  CM: { code: 'CM', zh: '喀麦隆', currency: 'XAF' },
  AO: { code: 'AO', zh: '安哥拉', currency: 'AOA' },
  ZM: { code: 'ZM', zh: '赞比亚', currency: 'ZMW' },
  ZW: { code: 'ZW', zh: '津巴布韦', currency: 'ZWL' },
  MZ: { code: 'MZ', zh: '莫桑比克', currency: 'MZN' },
  BW: { code: 'BW', zh: '博茨瓦纳', currency: 'BWP' },
  NA: { code: 'NA', zh: '纳米比亚', currency: 'NAD' },
  MU: { code: 'MU', zh: '毛里求斯', currency: 'MUR' },
  CD: { code: 'CD', zh: '刚果(金)', currency: 'CDF' },
  MG: { code: 'MG', zh: '马达加斯加', currency: 'MGA' }
}

// Common 3-letter ISO alpha-3 & non-standard aliases -> ISO 2-letter code
const CODE_ALIASES: Record<string, string> = {
  DAZ: 'DZ',
  DZA: 'DZ',
  ALG: 'DZ',
  TZA: 'TZ',
  TAN: 'TZ',
  BOL: 'BO',
  UK: 'GB',
  GBR: 'GB',
  USA: 'US',
  UAE: 'AE',
  ARE: 'AE',
  KSA: 'SA',
  SAU: 'SA',
  JPN: 'JP',
  KOR: 'KR',
  TUR: 'TR',
  PHL: 'PH',
  UKR: 'UA',
  IRQ: 'IQ',
  NGA: 'NG',
  HKG: 'HK',
  TWN: 'TW',
  MAC: 'MO',
  SGP: 'SG',
  MYS: 'MY',
  THA: 'TH',
  VNM: 'VN',
  IDN: 'ID',
  IND: 'IN',
  PAK: 'PK',
  BGD: 'BD',
  BRA: 'BR',
  MEX: 'MX',
  ARG: 'AR',
  CHL: 'CL',
  COL: 'CO',
  PER: 'PE',
  EGY: 'EG',
  ZAF: 'ZA',
  KEN: 'KE',
  GHA: 'GH'
}

const regionDisplayNames =
  typeof Intl !== 'undefined' && typeof Intl.DisplayNames !== 'undefined'
    ? new Intl.DisplayNames(['zh-CN'], { type: 'region' })
    : null

export function getCountryMeta(code: string): CountryMeta {
  const upper = (code || '').trim().toUpperCase()
  if (!upper) {
    return { code: '', zh: '', currency: '' }
  }
  if (COUNTRY_MAP[upper]) {
    return COUNTRY_MAP[upper]
  }
  const iso2 = CODE_ALIASES[upper] || upper
  if (COUNTRY_MAP[iso2]) {
    return { ...COUNTRY_MAP[iso2], code: upper }
  }
  if (regionDisplayNames && /^[A-Z]{2}$/.test(iso2)) {
    try {
      const zhName = regionDisplayNames.of(iso2)
      if (zhName && zhName.toUpperCase() !== iso2) {
        return { code: upper, zh: zhName, currency: '' }
      }
    } catch {
      // ignore invalid region codes
    }
  }
  return { code: upper, zh: upper, currency: '' }
}

export function getCountryLabel(code: string): string {
  const upper = (code || '').trim().toUpperCase()
  if (!upper) return ''
  const meta = getCountryMeta(upper)
  return meta.zh && meta.zh !== upper ? `${meta.zh} (${upper})` : upper
}
