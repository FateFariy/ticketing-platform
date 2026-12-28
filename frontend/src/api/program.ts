import {get, post, SERVICE_BASE} from '@/api/http'
import type {
  GetProgramDetailResp,
  ListProgramTypesResp,
  RemainResp,
  SearchProgramsReq,
  SearchProgramsResp,
} from '@/api/types/program'

/** 检索节目，条件走 POST body，未传字段视为不过滤 */
export function searchPrograms(body: SearchProgramsReq = {}): Promise<SearchProgramsResp> {
  return post<SearchProgramsResp>(`${SERVICE_BASE.program}/search`, body)
}

/** 查询节目类型树，空结果返回空数组 */
export function listProgramTypes(): Promise<ListProgramTypesResp> {
  return get<ListProgramTypesResp>(`${SERVICE_BASE.program}/program-types`)
}

/** 查询节目详情；传入当前登录用户 userId 时后端补齐收藏状态 */
export function getProgramDetail(
  programId: string,
  userId?: string | null,
): Promise<GetProgramDetailResp> {
  return get<GetProgramDetailResp>(`${SERVICE_BASE.program}/${programId}`, {
    params: userId ? {userId} : undefined,
  })
}

/** 查询指定票档的实时余量 */
export function getRemain(programId: string, ticketCategoryId: string): Promise<RemainResp> {
  return get<RemainResp>(
    `${SERVICE_BASE.program}/${programId}/categories/${ticketCategoryId}/remain`,
  )
}
