export const awardCategories = ['校级', '省部级', '省级', '国家级', '国际级']

export const awardParticipationOptions = [
  { value: 'individual', label: '个人' },
  { value: 'team', label: '团体' },
]

export const awardLevelOptions = [
  '特等奖', '一等奖', '二等奖', '三等奖', '金奖', '银奖', '铜奖', '冠军', '亚军', '季军',
]

export function storedAwardLevel(name, combined) {
  if (awardLevelOptions.includes(name)) return name
  return awardLevelOptions.find(level => combined?.includes(level)) || ''
}
