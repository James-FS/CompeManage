import uploadPolicy from '../../../../CompeManage_backend/controllers/upload_policy.json'

const { maxSizeMb, extensionGroups, businessTypes } = uploadPolicy

export const fileUploadPolicies = Object.fromEntries(
  Object.entries(businessTypes).map(([businessType, group]) => {
    const extensions = extensionGroups[group]
    const maxFiles = { competition_work: 10, award_proof: 1, feedback: 10 }[businessType] ?? 5
    return [businessType, {
      accept: extensions.join(','),
      maxSizeMb,
      maxFiles,
      multiple: maxFiles > 1,
      helperText: `支持 ${extensions.map(extension => extension.slice(1).toUpperCase()).join('、')}。最多 ${maxFiles} 个文件，每个不超过 ${maxSizeMb} MB。`,
    }]
  }),
)

export const importFilePolicies = {
  competitionDirectory: {
    accept: '.xlsx,.xls',
    maxSizeMb: 20,
    helperText: '支持 XLS、XLSX；文件不超过 20 MB。',
  },
  awardImport: {
    accept: '.xlsx',
    maxSizeMb: 20,
    helperText: '支持 XLSX；文件不超过 20 MB。',
  },
}
