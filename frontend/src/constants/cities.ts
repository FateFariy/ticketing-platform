/** 全国哨兵值，由选择器单独常驻首项 */
export const NATIONWIDE = '全国'

/** 城市候选项 */
export interface CityOption {
  name: string // 中文城市名
  pinyin: string // 小写全拼拼音
}

/** 热门城市：在选择器中优先于全部城市展示 */
export const HOT_CITIES: CityOption[] = [
  { name: '上海', pinyin: 'shanghai' },
  { name: '北京', pinyin: 'beijing' },
  { name: '广州', pinyin: 'guangzhou' },
  { name: '深圳', pinyin: 'shenzhen' },
  { name: '杭州', pinyin: 'hangzhou' },
  { name: '成都', pinyin: 'chengdu' },
  { name: '重庆', pinyin: 'chongqing' },
  { name: '西安', pinyin: 'xian' },
  { name: '武汉', pinyin: 'wuhan' },
  { name: '南京', pinyin: 'nanjing' },
]

/** 全部城市：至少 30 个国内城市，按全拼升序排列 */
export const ALL_CITIES: CityOption[] = [
  { name: '鞍山', pinyin: 'anshan' },
  { name: '保定', pinyin: 'baoding' },
  { name: '包头', pinyin: 'baotou' },
  { name: '北京', pinyin: 'beijing' },
  { name: '长春', pinyin: 'changchun' },
  { name: '长沙', pinyin: 'changsha' },
  { name: '成都', pinyin: 'chengdu' },
  { name: '重庆', pinyin: 'chongqing' },
  { name: '大连', pinyin: 'dalian' },
  { name: '大庆', pinyin: 'daqing' },
  { name: '大同', pinyin: 'datong' },
  { name: '东莞', pinyin: 'dongguan' },
  { name: '佛山', pinyin: 'foshan' },
  { name: '福州', pinyin: 'fuzhou' },
  { name: '广州', pinyin: 'guangzhou' },
  { name: '桂林', pinyin: 'guilin' },
  { name: '贵阳', pinyin: 'guiyang' },
  { name: '哈尔滨', pinyin: 'haerbin' },
  { name: '海口', pinyin: 'haikou' },
  { name: '杭州', pinyin: 'hangzhou' },
  { name: '合肥', pinyin: 'hefei' },
  { name: '呼和浩特', pinyin: 'huhehaote' },
  { name: '吉林', pinyin: 'jilin' },
  { name: '济南', pinyin: 'jinan' },
  { name: '昆明', pinyin: 'kunming' },
  { name: '兰州', pinyin: 'lanzhou' },
  { name: '拉萨', pinyin: 'lasa' },
  { name: '洛阳', pinyin: 'luoyang' },
  { name: '南昌', pinyin: 'nanchang' },
  { name: '南京', pinyin: 'nanjing' },
  { name: '南宁', pinyin: 'nanning' },
  { name: '宁波', pinyin: 'ningbo' },
  { name: '青岛', pinyin: 'qingdao' },
  { name: '秦皇岛', pinyin: 'qinhuangdao' },
  { name: '泉州', pinyin: 'quanzhou' },
  { name: '三亚', pinyin: 'sanya' },
  { name: '上海', pinyin: 'shanghai' },
  { name: '沈阳', pinyin: 'shenyang' },
  { name: '深圳', pinyin: 'shenzhen' },
  { name: '石家庄', pinyin: 'shijiazhuang' },
  { name: '苏州', pinyin: 'suzhou' },
  { name: '太原', pinyin: 'taiyuan' },
  { name: '唐山', pinyin: 'tangshan' },
  { name: '天津', pinyin: 'tianjin' },
  { name: '温州', pinyin: 'wenzhou' },
  { name: '武汉', pinyin: 'wuhan' },
  { name: '乌鲁木齐', pinyin: 'wulumuqi' },
  { name: '无锡', pinyin: 'wuxi' },
  { name: '厦门', pinyin: 'xiamen' },
  { name: '西安', pinyin: 'xian' },
  { name: '西宁', pinyin: 'xining' },
  { name: '烟台', pinyin: 'yantai' },
  { name: '银川', pinyin: 'yinchuan' },
  { name: '郑州', pinyin: 'zhengzhou' },
  { name: '中山', pinyin: 'zhongshan' },
  { name: '珠海', pinyin: 'zhuhai' },
]
