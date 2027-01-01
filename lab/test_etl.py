import unittest
from check_etl import verify,micros
def ts(ms):return f'2026-01-01T00:00:00.{ms:03}Z'
def rec(k,n,d=1):return dict(topic=k,sourceTimestamp=ts(n),processedAt=ts(n+d))
class Check(unittest.TestCase):
    def test_accept(self):
        r=verify([rec('A',0),rec('B',0),rec('B',10),rec('A',10,9)],['A','B'],micros(ts(0)),2)
        self.assertTrue(r['ok'])
    def test_reject(self):
        r=verify([rec('A',10,10),rec('A',0),rec('A',0),rec('C',0),rec('B',1),rec('B',10,-1)],['A','B'],micros(ts(0)),2)
        self.assertFalse(r['ok'])
        for key in ('missing','late','duplicate','offGrid','unexpected','outOfOrder','negativeDelay'):
            self.assertEqual(r[key],1,key)
if __name__=='__main__':unittest.main()

