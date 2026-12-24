// Walkthrough only. Replace with the generated client after the backend merges.
import { Injectable } from '@angular/core';
import { of } from 'rxjs';

export type PropertyStatus = 'active' | 'ended';

export interface PropertyQuery {
  page: number;
  pageSize: number;
  status: PropertyStatus | null;
  sort: 'name' | '-name';
}

const longName =
  '三和河岸生活園區第一期青年共居住宅暨社區公共服務中心東側景觀電梯大樓附設地下停車場及管理中心北側別館';
const longAddress =
  '臺北市範例區示範里十二鄰河岸景觀大道三段一百二十八巷三十六弄十八號之二十五樓之一三和河岸生活園區第一期青年共居住宅東區第二棟南側入口管理中心旁空中花園連通走廊盡頭右側第一間附地下二樓平面停車位第十八號';
const longLandlord =
  '三和國際不動產租賃住宅包租代管與社區營運維護管理顧問股份有限公司臺北市信義區市政府捷運站前營業分公司';

function property(
  name: string,
  shortName: string | null,
  address: string,
  landlord: string,
  status: PropertyStatus,
  editable = true,
) {
  return {
    id: name,
    name,
    shortName,
    displayName: shortName ?? name,
    address,
    landlord,
    status,
    allowedActions: editable ? ['leasing.property.update'] : [],
  };
}

const properties = [
  property(longName, null, longAddress, longLandlord, 'active'),
  property('大安花園公寓', '大安花園', '臺北市範例區花園路 8 號', '春和置業', 'ended', false),
  property('山景大樓', null, '新北市範例區山景街 12 號', '山林開發', 'active'),
  property(
    '中庭一期住宅',
    '中庭一期',
    '新北市範例區中庭路三段 126 巷 18 號 3 樓',
    '晴空資產',
    'active',
    false,
  ),
  property('天晴大廈', null, '臺北市範例區天晴路 7 號', '春和置業', 'ended'),
  property('文心公寓', null, '臺中市範例區文心街 36 號', '文禾住宅', 'active'),
  property('日光社區東棟', '日光東棟', '臺中市範例區日光路 25 號', '晨光開發', 'active'),
  property('水岸公寓', null, '臺北市範例區水岸街 16 號', '春和置業', 'active'),
  property('北苑大樓', null, '臺北市範例區北苑路 91 號', '北苑資產', 'active'),
  property('永春華廈', null, '新北市範例區永春路 22 號', '晴空資產', 'active'),
  property('光明公寓', null, '臺北市範例區光明路 53 號', '晨光開發', 'active'),
  property('安和新村', null, '臺中市範例區安和街 9 號', '春和置業', 'active'),
  property('竹園社區', null, '新竹市範例區竹園路 15 號', '山林開發', 'active'),
  property('和平公寓', null, '新北市範例區和平街 2 號', '文禾住宅', 'ended'),
  property('明月大樓', null, '新北市範例區明月路 17 號', '晴空資產', 'active'),
  property('東林社區', null, '臺北市範例區東林街 35 號', '山林開發', 'active'),
  property('松柏華廈', null, '臺中市範例區松柏路 56 號', '山林開發', 'active'),
  property('南園公寓', null, '臺北市範例區南園街 63 號', '北苑資產', 'active'),
  property('星河大樓', null, '新北市範例區星河路 21 號', '晨光開發', 'active'),
  property('春風華廈', null, '臺中市範例區春風路 27 號', '春和置業', 'active'),
  property('海景社區', null, '新北市範例區海景路 12 號', '晴空資產', 'active'),
  property('清溪公寓', null, '新北市範例區清溪街 29 號', '文禾住宅', 'active'),
  property('福星大樓', null, '臺中市範例區福星街 76 號', '晨光開發', 'active'),
  property('綠庭華廈', null, '新竹市範例區綠庭街 33 號', '山林開發', 'active'),
  property('樂居社區', null, '臺北市範例區樂居路 16 號', '北苑資產', 'active'),
  property('靜園公寓', null, '臺中市範例區靜園街 49 號', '春和置業', 'ended'),
];

@Injectable({ providedIn: 'root' })
export class PropertyWalkthrough {
  listProperties({ page, pageSize, status, sort }: PropertyQuery) {
    const matches = properties.filter((item) => !status || item.status === status);
    if (sort === '-name') matches.reverse();
    const start = (page - 1) * pageSize;
    return of({
      items: matches.slice(start, start + pageSize),
      total: matches.length,
      page,
      pageSize,
    });
  }
}
