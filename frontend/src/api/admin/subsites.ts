/**
 * Admin Multi-Tenant Subsites API endpoints
 */

import { apiClient } from '../client'

export interface SubsiteDomain {
  id: number
  subsite_id: number
  domain: string
  status: 'pending' | 'verified' | 'active' | 'revoked'
}

export interface Subsite {
  id: number
  owner_user_id: number
  status: 'pending' | 'active' | 'suspended' | 'closed'
  site_name: string
  site_subtitle: string
  logo_url: string
  contact_url: string
  footer_text: string
  payment_enabled?: boolean
  custom_menus_enabled?: boolean
  created_at: string
  domains?: SubsiteDomain[]
  group_count?: number
  customer_count?: number
}

export interface SubsiteGroup {
  group_id: number
  group_name: string
  enabled: boolean
  display_name: string
  purchase_multiplier: number
  sell_multiplier: number
}

export interface SubsiteCustomer {
  id: number
  username: string
  email: string
  status: string
  balance: number
  created_at: string
}

export interface SubsiteSettings {
  teams_enabled: boolean
  subsites_enabled: boolean
}

export interface SubsiteBrandInput {
  site_name: string
  site_subtitle?: string
  logo_url?: string
  contact_url?: string
  footer_text?: string
  payment_enabled?: boolean
  custom_menus_enabled?: boolean
  status?: 'active' | 'suspended'
}

export interface SubsiteGroupInput {
  group_id: number
  enabled: boolean
  display_name?: string
  sell_multiplier?: number
}

export async function getSettings(): Promise<SubsiteSettings> {
  const { data } = await apiClient.get<SubsiteSettings>('/admin/subsites/settings')
  return data
}

export async function saveSettings(payload: SubsiteSettings): Promise<SubsiteSettings> {
  const { data } = await apiClient.put<SubsiteSettings>('/admin/subsites/settings', payload)
  return data
}

export async function list(): Promise<Subsite[]> {
  const { data } = await apiClient.get<Subsite[]>('/admin/subsites')
  return data
}

export async function create(payload: SubsiteBrandInput): Promise<Subsite> {
  const { data } = await apiClient.post<Subsite>('/admin/subsites', payload)
  return data
}

export async function updateBrand(id: number, payload: SubsiteBrandInput): Promise<void> {
  await apiClient.put(`/admin/subsites/${id}`, payload)
}

export async function setStatus(id: number, status: 'active' | 'suspended' | 'closed'): Promise<void> {
  await apiClient.put(`/admin/subsites/${id}/status`, { status })
}

export async function listDomains(id: number): Promise<SubsiteDomain[]> {
  const { data } = await apiClient.get<SubsiteDomain[]>(`/admin/subsites/${id}/domains`)
  return data
}

export async function addDomain(id: number, domain: string): Promise<SubsiteDomain> {
  const { data } = await apiClient.post<SubsiteDomain>(`/admin/subsites/${id}/domains`, { domain })
  return data
}

export async function deleteDomain(id: number, domainId: number): Promise<void> {
  await apiClient.delete(`/admin/subsites/${id}/domains/${domainId}`)
}

export async function listGroups(id: number): Promise<SubsiteGroup[]> {
  const { data } = await apiClient.get<SubsiteGroup[]>(`/admin/subsites/${id}/groups`)
  return data
}

export async function saveGroup(id: number, payload: SubsiteGroupInput): Promise<void> {
  await apiClient.put(`/admin/subsites/${id}/groups`, payload)
}

export async function deleteGroup(id: number, groupId: number): Promise<void> {
  await apiClient.delete(`/admin/subsites/${id}/groups/${groupId}`)
}

export async function listCustomers(id: number, page = 1, pageSize = 50): Promise<SubsiteCustomer[]> {
  const { data } = await apiClient.get<SubsiteCustomer[]>(`/admin/subsites/${id}/customers`, {
    params: { page, page_size: pageSize }
  })
  return data
}

export const subsitesAPI = {
  getSettings,
  saveSettings,
  list,
  create,
  updateBrand,
  setStatus,
  listDomains,
  addDomain,
  deleteDomain,
  listGroups,
  saveGroup,
  deleteGroup,
  listCustomers
}

export default subsitesAPI
