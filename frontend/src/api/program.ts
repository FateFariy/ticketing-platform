import { get, post } from '@/api/http'
import type {
  GetProgramDetailResp,
  RemainResp,
  SearchProgramsReq,
  SearchProgramsResp,
} from '@/api/types/program'

/** 检索节目，条件走 POST body，未传字段视为不过滤 */
export function searchPrograms(body: SearchProgramsReq = {}): Promise<SearchProgramsResp> {
  return post<SearchProgramsResp>('/programs', body)
}

/** 查询节目详情 */
export function getProgramDetail(programId: string): Promise<GetProgramDetailResp> {
  return get<GetProgramDetailResp>(`/programs/${programId}`)
}

/** 查询指定票档的实时余量 */
export function getRemain(programId: string, ticketCategoryId: string): Promise<RemainResp> {
  return get<RemainResp>(`/programs/${programId}/categories/${ticketCategoryId}/remain`)
}
