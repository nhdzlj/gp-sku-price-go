export interface CountryMeta {
  code: string
  zh: string
  currency: string
}

const COUNTRY_MAP: Record<string, CountryMeta> = {
  US: { code: 'US', zh: '美国', currency: 'USD' },
  PH: { code: 'PH', zh: '菲律宾', currency: 'PHP' },
  UA: { code: 'UA', zh: '乌克兰', currency: 'UAH' },
  JP: { code: 'JP', zh: '日本', currency: 'JPY' },
  KR: { code: 'KR', zh: '韩国', currency: 'KRW' },
  GB: { code: 'GB', zh: '英国', currency: 'GBP' },
  DE: { code: 'DE', zh: '德国', currency: 'EUR' },
  FR: { code: 'FR', zh: '法国', currency: 'EUR' },
  CA: { code: 'CA', zh: '加拿大', currency: 'CAD' },
  AU: { code: 'AU', zh: '澳大利亚', currency: 'AUD' },
  NZ: { code: 'NZ', zh: '新西兰', currency: 'NZD' },
  TW: { code: 'TW', zh: '中国台湾', currency: 'TWD' },
  HK: { code: 'HK', zh: '中国香港', currency: 'HKD' },
  MO: { code: 'MO', zh: '中国澳门', currency: 'MOP' },
  SG: { code: 'SG', zh: '新加坡', currency: 'SGD' },
  MY: { code: 'MY', zh: '马来西亚', currency: 'MYR' },
  TH: { code: 'TH', zh: '泰国', currency: 'THB' },
  VN: { code: 'VN', zh: '越南', currency: 'VND' },
  ID: { code: 'ID', zh: '印度尼西亚', currency: 'IDR' },
  IN: { code: 'IN', zh: '印度', currency: 'INR' },
  PK: { code: 'PK', zh: '巴基斯坦', currency: 'PKR' },
  BD: { code: 'BD', zh: '孟加拉国', currency: 'BDT' },
  LK: { code: 'LK', zh: '斯里兰卡', currency: 'LKR' },
  BR: { code: 'BR', zh: '巴西', currency: 'BRL' },
  MX: { code: 'MX', zh: '墨西哥', currency: 'MXN' },
  CL: { code: 'CL', zh: '智利', currency: 'CLP' },
  CO: { code: 'CO', zh: '哥伦比亚', currency: 'COP' },
  CR: { code: 'CR', zh: '哥斯达黎加', currency: 'CRC' },
  PE: { code: 'PE', zh: '秘鲁', currency: 'PEN' },
  AR: { code: 'AR', zh: '阿根廷', currency: 'ARS' },
  TR: { code: 'TR', zh: '土耳其', currency: 'TRY' },
  RU: { code: 'RU', zh: '俄罗斯', currency: 'RUB' },
  KZ: { code: 'KZ', zh: '哈萨克斯坦', currency: 'KZT' },
  PL: { code: 'PL', zh: '波兰', currency: 'PLN' },
  CZ: { code: 'CZ', zh: '捷克', currency: 'CZK' },
  DK: { code: 'DK', zh: '丹麦', currency: 'DKK' },
  SE: { code: 'SE', zh: '瑞典', currency: 'SEK' },
  NO: { code: 'NO', zh: '挪威', currency: 'NOK' },
  CH: { code: 'CH', zh: '瑞士', currency: 'CHF' },
  NL: { code: 'NL', zh: '荷兰', currency: 'EUR' },
  ES: { code: 'ES', zh: '西班牙', currency: 'EUR' },
  IT: { code: 'IT', zh: '意大利', currency: 'EUR' },
  PT: { code: 'PT', zh: '葡萄牙', currency: 'EUR' },
  BE: { code: 'BE', zh: '比利时', currency: 'EUR' },
  AT: { code: 'AT', zh: '奥地利', currency: 'EUR' },
  IE: { code: 'IE', zh: '爱尔兰', currency: 'EUR' },
  FI: { code: 'FI', zh: '芬兰', currency: 'EUR' },
  GR: { code: 'GR', zh: '希腊', currency: 'EUR' },
  HU: { code: 'HU', zh: '匈牙利', currency: 'HUF' },
  RO: { code: 'RO', zh: '罗马尼亚', currency: 'RON' },
  BG: { code: 'BG', zh: '保加利亚', currency: 'BGN' },
  GE: { code: 'GE', zh: '格鲁吉亚', currency: 'GEL' },
  IL: { code: 'IL', zh: '以色列', currency: 'ILS' },
  IQ: { code: 'IQ', zh: '伊拉克', currency: 'IQD' },
  SA: { code: 'SA', zh: '沙特阿拉伯', currency: 'SAR' },
  AE: { code: 'AE', zh: '阿联酋', currency: 'AED' },
  QA: { code: 'QA', zh: '卡塔尔', currency: 'QAR' },
  KW: { code: 'KW', zh: '科威特', currency: 'KWD' },
  BH: { code: 'BH', zh: '巴林', currency: 'BHD' },
  OM: { code: 'OM', zh: '阿曼', currency: 'OMR' },
  JO: { code: 'JO', zh: '约旦', currency: 'JOD' },
  EG: { code: 'EG', zh: '埃及', currency: 'EGP' },
  DZ: { code: 'DZ', zh: '阿尔及利亚', currency: 'DZD' },
  DAZ: { code: 'DAZ', zh: '阿尔及利亚', currency: 'DZD' },
  MA: { code: 'MA', zh: '摩洛哥', currency: 'MAD' },
  TN: { code: 'TN', zh: '突尼斯', currency: 'TND' },
  ZA: { code: 'ZA', zh: '南非', currency: 'ZAR' },
  NG: { code: 'NG', zh: '尼日利亚', currency: 'NGN' },
  KE: { code: 'KE', zh: '肯尼亚', currency: 'KES' },
  GH: { code: 'GH', zh: '加纳', currency: 'GHS' },
  CI: { code: 'CI', zh: '科特迪瓦', currency: 'XOF' }
}

export function getCountryLabel(code: string): string {
  const upper = (code || '').toUpperCase()
  const meta = COUNTRY_MAP[upper]
  return meta ? `${meta.zh} (${upper})` : upper
}

export function getCountryMeta(code: string): CountryMeta {
  const upper = (code || '').toUpperCase()
  return COUNTRY_MAP[upper] || { code: upper, zh: upper, currency: '' }
}
