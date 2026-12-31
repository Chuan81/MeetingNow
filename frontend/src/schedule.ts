import request from './api'

export interface Slot {
  id: number
  start_time: string
  end_time: string
  status: string
}

export interface ScheduleRoom {
  id: number
  name: string
  location: string
  equipment: string
  capacity: number
  status: string
  need_approval: boolean
  min_advance_time: number
  slots: Slot[]
}

export async function getSchedule(start: Date, end: Date): Promise<ScheduleRoom[]> {
  const { data } = await request.get<ScheduleRoom[]>('/schedule', {
    params: { start: start.toISOString(), end: end.toISOString() },
  })
  return data
}
