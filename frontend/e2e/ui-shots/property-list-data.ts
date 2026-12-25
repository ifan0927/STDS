import type { PropertyListItem, PropertyStatus } from '../../src/app/api/generated/client/model';

const longName =
  '三和河岸生活園區第一期青年共居住宅暨社區公共服務中心東側景觀電梯大樓附設地下停車場及管理中心北側別館';
const longAddress =
  '臺北市範例區示範里十二鄰河岸景觀大道三段一百二十八巷三十六弄十八號之二十五樓之一三和河岸生活園區第一期青年共居住宅東區第二棟南側入口管理中心旁空中花園連通走廊盡頭右側第一間附地下二樓平面停車位第十八號';
const longLandlord =
  '三和國際不動產租賃住宅包租代管與社區營運維護管理顧問股份有限公司臺北市信義區市政府捷運站前營業分公司';

let sequence = 0;
function property(
  displayName: string,
  address: string,
  landlordName: string,
  status: PropertyStatus,
  editable = true,
): PropertyListItem {
  const suffix = String(++sequence).padStart(12, '0');
  return {
    id: `0193f0a0-0000-7000-8000-${suffix}`,
    landlordId: `0193f0a1-0000-7000-8000-${suffix}`,
    displayName,
    address,
    landlordName,
    status,
    allowedActions: editable ? ['leasing.property.update'] : [],
    blockedActions: [],
  };
}

export const properties = [
  property(longName, longAddress, longLandlord, 'managed'),
  property('大安花園', '臺北市範例區花園路 8 號', '春和置業', 'ended', false),
  property('山景大樓', '新北市範例區山景街 12 號', '山林開發', 'managed'),
  property('中庭一期', '新北市範例區中庭路三段 126 巷 18 號 3 樓', '晴空資產', 'managed', false),
  property('天晴大廈', '臺北市範例區天晴路 7 號', '春和置業', 'ended'),
  property('文心公寓', '臺中市範例區文心街 36 號', '文禾住宅', 'managed'),
  property('日光東棟', '臺中市範例區日光路 25 號', '晨光開發', 'managed'),
  property('水岸公寓', '臺北市範例區水岸街 16 號', '春和置業', 'managed'),
  property('北苑大樓', '臺北市範例區北苑路 91 號', '北苑資產', 'managed'),
  property('永春華廈', '新北市範例區永春路 22 號', '晴空資產', 'managed'),
  property('光明公寓', '臺北市範例區光明路 53 號', '晨光開發', 'managed'),
  property('安和新村', '臺中市範例區安和街 9 號', '春和置業', 'managed'),
  property('竹園社區', '新竹市範例區竹園路 15 號', '山林開發', 'managed'),
  property('和平公寓', '新北市範例區和平街 2 號', '文禾住宅', 'ended'),
  property('明月大樓', '新北市範例區明月路 17 號', '晴空資產', 'managed'),
  property('東林社區', '臺北市範例區東林街 35 號', '山林開發', 'managed'),
  property('松柏華廈', '臺中市範例區松柏路 56 號', '山林開發', 'managed'),
  property('南園公寓', '臺北市範例區南園街 63 號', '北苑資產', 'managed'),
  property('星河大樓', '新北市範例區星河路 21 號', '晨光開發', 'managed'),
  property('春風華廈', '臺中市範例區春風路 27 號', '春和置業', 'managed'),
  property('海景社區', '新北市範例區海景路 12 號', '晴空資產', 'managed'),
  property('清溪公寓', '新北市範例區清溪街 29 號', '文禾住宅', 'managed'),
  property('福星大樓', '臺中市範例區福星街 76 號', '晨光開發', 'managed'),
  property('綠庭華廈', '新竹市範例區綠庭街 33 號', '山林開發', 'managed'),
  property('樂居社區', '臺北市範例區樂居路 16 號', '北苑資產', 'managed'),
  property('靜園公寓', '臺中市範例區靜園街 49 號', '春和置業', 'ended'),
];
