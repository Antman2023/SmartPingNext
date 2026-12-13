// Config stores unbracketed literals. Only the HTTP authority needs brackets.
export function nodeEndpoint(address: string, port: number): string {
  const host = address.includes(':') ? '[' + address + ']' : address
  return host + ':' + port
}
