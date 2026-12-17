export const METHODS = [
  ['card', 'Перевод на карту'],
  ['cash', 'Наличные'],
  ['other', 'Другое'],
]
export const methodName = (m) => METHODS.find((x) => x[0] === m)?.[1] || 'Выплата'
export const ROLES = { admin: 'администратор', parent: 'родитель', observer: 'наблюдатель', child: 'ребёнок' }
