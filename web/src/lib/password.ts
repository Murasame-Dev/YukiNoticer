export interface PasswordStrength {
  value: number
  level: 'empty' | 'weak' | 'good' | 'strong'
}

export function evaluatePasswordStrength(pwd: string): PasswordStrength {
  if (!pwd) return { value: 0, level: 'empty' }
  let score = 0
  if (pwd.length >= 6) score += 25
  if (pwd.length >= 10) score += 25
  if (/[A-Z]/.test(pwd) && /[a-z]/.test(pwd)) score += 20
  if (/\d/.test(pwd)) score += 15
  if (/[^A-Za-z0-9]/.test(pwd)) score += 15
  const clamped = Math.min(100, score)
  if (clamped < 45) return { value: clamped, level: 'weak' }
  if (clamped < 75) return { value: clamped, level: 'good' }
  return { value: clamped, level: 'strong' }
}
