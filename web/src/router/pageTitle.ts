export function pageTitle(page: string, localName?: string) {
  const name = localName?.trim()
  const server = name && name !== '本机' ? name : 'SmartPingNext'
  return page ? `${page} - ${server}` : server
}
